package main

import (
	"bytes"
	"encoding/binary"
	"flag"
	"fmt"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"
)

const (
	msgPositionRelative = 0x00
	msgPositionAbsolute = 0x01
	msgWheel            = 0x02
	msgVisible          = 0x03
	msgKey              = 0x04
	msgUnicode          = 0x05
	msgShutdown         = 0x06
	msgVoiceStart       = 0x10
	msgVoicePCM         = 0x11
	msgVoiceStop        = 0x12
	msgVoiceKey         = 0x13
)

const (
	tvActionKeyboard = 0x02
	keyYellow        = 0x0195
)

type Server struct {
	bridge     InputBridge
	voice      *VoiceController
	clipURL    string
	httpClient *http.Client
	listenAddr string

	absMu     sync.Mutex
	hasLastXY bool
	lastAbsX  int32
	lastAbsY  int32
	wheelRem  int32

	packets   atomic.Uint64
	activeMu  sync.RWMutex
	activeTV  string
	startedAt time.Time
}

func (s *Server) typeNonASCII(ch rune) error {
	if s.clipURL == "" {
		return nil
	}
	client := s.httpClient
	if client == nil {
		client = &http.Client{Timeout: 500 * time.Millisecond}
	}
	resp, err := client.Post(s.clipURL, "text/plain; charset=utf-8", bytes.NewBufferString(string(ch)))
	if err != nil {
		return err
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("clipboard helper returned HTTP %d", resp.StatusCode)
	}
	return s.bridge.Paste()
}

func (s *Server) resetAbsoluteTracking() {
	s.absMu.Lock()
	s.hasLastXY = false
	s.wheelRem = 0
	s.absMu.Unlock()
}

func (s *Server) handlePacket(ws *WSConn, data []byte) {
	if len(data) == 0 {
		return
	}
	s.packets.Add(1)
	if s.voice != nil && s.voice.HandlePacket(ws, data) {
		return
	}
	switch data[0] {
	case msgPositionRelative:
		if len(data) < 5 {
			return
		}
		dx := int32(int16(binary.LittleEndian.Uint16(data[1:3])))
		dy := int32(int16(binary.LittleEndian.Uint16(data[3:5])))
		if err := s.bridge.MoveRel(dx, dy); err != nil {
			log.Printf("MoveRel(%d, %d): %v", dx, dy, err)
		}

	case msgPositionAbsolute:
		if len(data) < 5 {
			return
		}
		x := int32(binary.LittleEndian.Uint16(data[1:3]))
		y := int32(binary.LittleEndian.Uint16(data[3:5]))
		s.absMu.Lock()
		if !s.hasLastXY {
			s.lastAbsX, s.lastAbsY = x, y
			s.hasLastXY = true
			s.absMu.Unlock()
			return
		}
		dx := x - s.lastAbsX
		dy := y - s.lastAbsY
		s.lastAbsX, s.lastAbsY = x, y
		s.absMu.Unlock()
		if err := s.bridge.MoveRel(dx, dy); err != nil {
			log.Printf("MoveRel from abs (%d, %d): %v", dx, dy, err)
		}

	case msgWheel:
		if len(data) < 3 {
			return
		}
		// DOM wheel deltaY > 0 means scroll down; Linux REL_WHEEL < 0 means scroll down.
		deltaY := int32(int16(binary.LittleEndian.Uint16(data[1:3])))
		if deltaY == 0 {
			return
		}
		s.absMu.Lock()
		s.wheelRem += -deltaY
		steps := s.wheelRem / 100
		if steps == 0 {
			if deltaY < 0 {
				steps = 1
			} else {
				steps = -1
			}
			s.wheelRem = 0
		} else {
			s.wheelRem -= steps * 100
		}
		s.absMu.Unlock()
		if err := s.bridge.Wheel(steps); err != nil {
			log.Printf("Wheel(%d): %v", steps, err)
		}

	case msgVisible:
		if len(data) < 2 {
			return
		}
		visible := data[1] != 0
		s.resetAbsoluteTracking()
		if visible {
			// Subtle 1px nudge brings Android's system pointer onto screen immediately.
			_ = s.bridge.MoveRel(1, 0)
			_ = s.bridge.MoveRel(-1, 0)
		}

	case msgKey:
		if len(data) < 4 {
			return
		}
		code := binary.LittleEndian.Uint16(data[1:3])
		pressed := (data[3] & 0x01) != 0

		switch code {
		case protoMouseLeft:
			_ = s.bridge.MouseButton(btnLeft, pressed)
		case protoMouseRight, keyYellow:
			_ = s.bridge.MouseButton(btnRight, pressed)
		case protoMouseMiddle:
			_ = s.bridge.MouseButton(btnMiddle, pressed)
		case protoBlueButton:
			if pressed && ws != nil {
				_ = ws.WriteFrame(wsOpBinary, []byte{tvActionKeyboard})
			}
		default:
			if linuxKey, ok := remoteToLinuxKey[code]; ok {
				if err := s.bridge.Key(linuxKey, pressed); err != nil {
					log.Printf("Key(0x%04x -> %d, %v): %v", code, linuxKey, pressed, err)
				}
			}
		}

	case msgUnicode:
		if len(data) < 3 {
			return
		}
		ch := rune(binary.LittleEndian.Uint16(data[1:3]))
		if ch == 0 {
			return
		}
		handled, err := s.bridge.TypeASCII(ch)
		if err != nil {
			log.Printf("TypeASCII(%q): %v", ch, err)
			return
		}
		if !handled {
			if err := s.typeNonASCII(ch); err != nil {
				log.Printf("typeNonASCII(%q): %v", ch, err)
			}
		}

	case msgShutdown:
		// Ignore Windows shutdown opcode on Android TV for safety.
	}
}

func detectStatusLang(r *http.Request) string {
	if r != nil {
		switch strings.ToLower(strings.TrimSpace(r.URL.Query().Get("lang"))) {
		case "ru":
			return "ru"
		case "uk":
			return "uk"
		case "en":
			return "en"
		}
		al := strings.ToLower(r.Header.Get("Accept-Language"))
		if strings.Contains(al, "uk") {
			return "uk"
		}
		if strings.Contains(al, "ru") {
			return "ru"
		}
	}
	return "en"
}

func (s *Server) serveStatusPage(w http.ResponseWriter, r *http.Request) {
	lang := detectStatusLang(r)
	s.activeMu.RLock()
	tv := s.activeTV
	s.activeMu.RUnlock()

	heading := "Magic Remote Bridge"
	statusLabel, statusVal := "Status /dev/uinput", "active"
	tvLabel, packetsLabel, uptimeLabel := "Connected TV", "Packets processed", "Uptime"
	if tv == "" {
		tv = "disconnected"
	}
	switch lang {
	case "ru":
		statusLabel, statusVal = "Статус /dev/uinput", "активен"
		tvLabel, packetsLabel, uptimeLabel = "Подключённый ТВ", "Обработано пакетов", "Аптайм"
		if tv == "disconnected" {
			tv = "не подключён"
		}
	case "uk":
		statusLabel, statusVal = "Статус /dev/uinput", "активний"
		tvLabel, packetsLabel, uptimeLabel = "Підключений ТБ", "Оброблено пакетів", "Аптайм"
		if tv == "disconnected" {
			tv = "не підключено"
		}
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	_, _ = fmt.Fprintf(w, `<!DOCTYPE html>
<html lang="%s"><head><meta charset="utf-8"><title>%s</title>
<style>body{font-family:sans-serif;background:#0f172a;color:#e2e8f0;padding:32px}
.card{max-width:560px;margin:auto;background:#1e293b;padding:24px;border-radius:12px;border:1px solid #334155}
.top{display:flex;justify-content:space-between;align-items:center}
.lang a{color:#38bdf8;text-decoration:none;margin-left:8px;font-size:14px}
.ok{color:#4ade80}</style></head>
<body><div class="card">
<div class="top"><h2>%s</h2><div class="lang"><a href="?lang=en">EN</a><a href="?lang=ru">RU</a><a href="?lang=uk">UK</a></div></div>
<p>%s: <b class="ok">%s</b></p>
<p>%s: <b>%s</b></p>
<p>%s: <b>%d</b></p>
<p>%s: <b>%s</b></p>
</div></body></html>`,
		lang, heading, heading, statusLabel, statusVal, tvLabel, tv,
		packetsLabel, s.packets.Load(), uptimeLabel, time.Since(s.startedAt).Round(time.Second))
}

func isVoiceOpcode(op byte) bool {
	return op == msgVoiceStart || op == msgVoicePCM || op == msgVoiceStop || op == msgVoiceKey
}

func (s *Server) serveWS(w http.ResponseWriter, r *http.Request) {
	if r.Header.Get("Upgrade") == "" {
		s.serveStatusPage(w, r)
		return
	}

	ws, err := UpgradeWebSocket(w, r)
	if err != nil {
		log.Printf("ws upgrade failed from %s: %v", r.RemoteAddr, err)
		return
	}
	defer ws.Close()

	voiceRole := strings.EqualFold(r.URL.Query().Get("role"), "voice")
	var usedPointer bool
	var usedVoice bool
	if !voiceRole {
		s.activeMu.Lock()
		s.activeTV = r.RemoteAddr
		s.activeMu.Unlock()
		log.Printf("TV connected: %s", r.RemoteAddr)
		s.resetAbsoluteTracking()
	} else {
		log.Printf("Voice WS connected: %s", r.RemoteAddr)
	}
	defer func() {
		if usedVoice && s.voice != nil {
			s.voice.OnWSDisconnect(ws)
		}
		if !voiceRole && (usedPointer || !usedVoice) {
			s.activeMu.Lock()
			if s.activeTV == r.RemoteAddr {
				s.activeTV = ""
			}
			s.activeMu.Unlock()
			// Ensure no mouse button remains stuck down if the TV disconnects mid-click.
			if s.bridge != nil {
				_ = s.bridge.MouseButton(btnLeft, false)
				_ = s.bridge.MouseButton(btnRight, false)
				_ = s.bridge.MouseButton(btnMiddle, false)
			}
		}
	}()

	stopPing := make(chan struct{})
	defer close(stopPing)
	go func() {
		ticker := time.NewTicker(15 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				if err := ws.WriteFrame(wsOpPing, nil); err != nil {
					return
				}
			case <-stopPing:
				return
			}
		}
	}()

	for {
		op, payload, err := ws.ReadMessage(45 * time.Second)
		if err != nil {
			if voiceRole {
				log.Printf("Voice WS disconnected (%s)", r.RemoteAddr)
			} else if err != io.EOF {
				log.Printf("TV disconnected (%s): %v", r.RemoteAddr, err)
			} else {
				log.Printf("TV disconnected (%s)", r.RemoteAddr)
			}
			return
		}
		if op == wsOpBinary {
			if len(payload) > 0 {
				if isVoiceOpcode(payload[0]) {
					usedVoice = true
				} else {
					usedPointer = true
				}
			}
			s.handlePacket(ws, payload)
		}
	}
}

func watchExecutableDeletion(httpSrv *http.Server) {
	exePath, err := os.Executable()
	if err != nil || exePath == "" {
		return
	}
	go func() {
		ticker := time.NewTicker(3 * time.Second)
		defer ticker.Stop()
		for range ticker.C {
			if target, err := os.Readlink("/proc/self/exe"); err == nil && strings.Contains(target, " (deleted)") {
				log.Printf("executable removed (%s), shutting down", target)
				_ = httpSrv.Close()
				return
			}
			if _, err := os.Stat(exePath); os.IsNotExist(err) {
				log.Printf("executable missing (%s), shutting down", exePath)
				_ = httpSrv.Close()
				return
			}
		}
	}()
}

func (s *Server) handleAPIStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		withCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	s.activeMu.RLock()
	tv := s.activeTV
	s.activeMu.RUnlock()

	vs := s.voice.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":             true,
		"addr":           s.listenAddr,
		"tv":             tv,
		"packets":        s.packets.Load(),
		"unicodePaste":   s.clipURL != "",
		"voiceSupported": vs.Supported,
		"voicePaired":    vs.Paired,
		"voiceActive":    vs.Active,
		"voiceStream":    vs.Connected,
		"voiceBytes":     vs.AudioBytes,
		"voiceError":     vs.LastError,
	})
}

func main() {
	addr := flag.String("addr", ":41230", "WebSocket listen address")
	clipURL := flag.String("clip-url", "", "Optional local HTTP URL for non-ASCII clipboard text injection")
	watchExe := flag.Bool("watch-exe", false, "Exit automatically when the binary is deleted (e.g. APK uninstalled)")
	voiceEnabled := flag.Bool("voice", true, "Enable Android TV voice bridge and Polo pairing")
	certDir := flag.String("cert-dir", "/data/local/tmp", "Directory to store AtvRemoteService pairing certificate")
	atvAddr := flag.String("atv", "", "Optional fixed AtvRemoteService control address (host:6466)")
	pairAddr := flag.String("pair", "", "Optional fixed AtvRemoteService pairing address (host:6467)")
	flag.Parse()

	bridge, err := NewUInputBridge()
	if err != nil {
		log.Fatalf("uinput init failed: %v", err)
	}
	defer bridge.Close()

	var voiceCtrl *VoiceController
	if *voiceEnabled {
		voiceCtrl = NewVoiceController(*certDir, *atvAddr, *pairAddr)
		if err := voiceCtrl.Init(); err != nil {
			log.Printf("voice init failed (continuing input-only): %v", err)
		} else {
			defer voiceCtrl.Close()
		}
	}

	srv := &Server{
		bridge:     bridge,
		voice:      voiceCtrl,
		clipURL:    strings.TrimSpace(*clipURL),
		httpClient: &http.Client{Timeout: 500 * time.Millisecond},
		listenAddr: *addr,
		startedAt:  time.Now(),
	}
	mux := http.NewServeMux()
	mux.HandleFunc("/", srv.serveWS)
	mux.HandleFunc("/health", func(w http.ResponseWriter, r *http.Request) {
		withCORS(w)
		_, _ = fmt.Fprintln(w, "ok")
	})
	mux.HandleFunc("/api/status", srv.handleAPIStatus)
	mux.HandleFunc("/voice/status", func(w http.ResponseWriter, r *http.Request) {
		srv.voice.HandleStatus(w, r)
	})
	mux.HandleFunc("/pair/start", func(w http.ResponseWriter, r *http.Request) {
		srv.voice.HandlePairStart(w, r)
	})
	mux.HandleFunc("/pair/pin", func(w http.ResponseWriter, r *http.Request) {
		srv.voice.HandlePairPin(w, r)
	})

	httpSrv := &http.Server{
		Addr:    *addr,
		Handler: mux,
	}

	if *watchExe {
		watchExecutableDeletion(httpSrv)
	}

	go func() {
		sigCh := make(chan os.Signal, 1)
		signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)
		<-sigCh
		log.Printf("shutting down")
		if voiceCtrl != nil {
			voiceCtrl.Close()
		}
		_ = httpSrv.Close()
	}()

	log.Printf("magicremotebridge listening on %s", *addr)
	if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatalf("ListenAndServe: %v", err)
	}
}
