package main

import (
	"bytes"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"log"
	"math/big"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

const (
	atvFakeSourceIP = "10.254.254.2"

	atvMsgConfigure   = 0x00
	atvMsgKeyEvent    = 0x02
	atvMsgVoiceStart  = 0x0b
	atvMsgVoiceStop   = 0x0c
	atvMsgVoiceConfig = 0x0d
	atvMsgVoicePacket = 0x0e
	atvMsgPong        = 0x15
)

type poloOuter struct {
	ProtocolVersion int             `json:"protocol_version"`
	Status          int             `json:"status"`
	Type            int             `json:"type,omitempty"`
	Payload         json.RawMessage `json:"payload,omitempty"`
}

type poloEncoding struct {
	Type         int `json:"type"`
	SymbolLength int `json:"symbol_length"`
}

func writePoloJSON(w io.Writer, msgType int, payload any) error {
	pBytes, err := json.Marshal(payload)
	if err != nil {
		return err
	}
	env := poloOuter{
		ProtocolVersion: 1,
		Status:          200,
		Type:            msgType,
		Payload:         pBytes,
	}
	raw, err := json.Marshal(env)
	if err != nil {
		return err
	}
	var hdr [4]byte
	binary.BigEndian.PutUint32(hdr[:], uint32(len(raw)))
	if _, err := w.Write(hdr[:]); err != nil {
		return err
	}
	_, err = w.Write(raw)
	return err
}

func readPoloJSON(r io.Reader) (poloOuter, error) {
	var hdr [4]byte
	if _, err := io.ReadFull(r, hdr[:]); err != nil {
		return poloOuter{}, err
	}
	ln := binary.BigEndian.Uint32(hdr[:])
	if ln > 1<<20 {
		return poloOuter{}, fmt.Errorf("polo message too large: 0x%x", ln)
	}
	buf := make([]byte, ln)
	if _, err := io.ReadFull(r, buf); err != nil {
		return poloOuter{}, err
	}
	var out poloOuter
	if err := json.Unmarshal(buf, &out); err != nil {
		return poloOuter{}, err
	}
	return out, nil
}

func loadOrCreateCert(certDir string) (tls.Certificate, *x509.Certificate, error) {
	certPath := filepath.Join(certDir, "atv_voice_cert.pem")
	keyPath := filepath.Join(certDir, "atv_voice_key.pem")

	if certPEM, err := os.ReadFile(certPath); err == nil {
		if keyPEM, err := os.ReadFile(keyPath); err == nil {
			if pair, err := tls.X509KeyPair(certPEM, keyPEM); err == nil && len(pair.Certificate) > 0 {
				if leaf, err := x509.ParseCertificate(pair.Certificate[0]); err == nil {
					pair.Leaf = leaf
					return pair, leaf, nil
				}
			}
		}
	}

	priv, err := rsa.GenerateKey(rand.Reader, 2048)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	serial, _ := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	tmpl := &x509.Certificate{
		SerialNumber: serial,
		Subject: pkix.Name{
			CommonName:   "MagicRemoteBridge",
			Organization: []string{"MagicRemoteBridge"},
		},
		NotBefore:             time.Now().Add(-24 * time.Hour),
		NotAfter:              time.Now().Add(10 * 365 * 24 * time.Hour),
		KeyUsage:              x509.KeyUsageDigitalSignature | x509.KeyUsageKeyEncipherment,
		ExtKeyUsage:           []x509.ExtKeyUsage{x509.ExtKeyUsageClientAuth},
		BasicConstraintsValid: true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &priv.PublicKey, priv)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	certPEM := pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})
	keyPEM := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(priv)})
	_ = os.MkdirAll(certDir, 0700)
	_ = os.WriteFile(certPath, certPEM, 0600)
	_ = os.WriteFile(keyPath, keyPEM, 0600)

	pair, err := tls.X509KeyPair(certPEM, keyPEM)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	leaf, err := x509.ParseCertificate(der)
	if err != nil {
		return tls.Certificate{}, nil, err
	}
	pair.Leaf = leaf
	return pair, leaf, nil
}

// PairingSession manages a Polo v1 TLS pairing handshake with AtvRemoteService (:6467).
type PairingSession struct {
	mu        sync.Mutex
	conn      *tls.Conn
	clientPub *rsa.PublicKey
	serverPub *rsa.PublicKey
	active    bool
}

func (p *PairingSession) Close() {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.conn != nil {
		_ = p.conn.Close()
		p.conn = nil
	}
	p.active = false
}

func (p *PairingSession) Start(addr string, cert tls.Certificate, leaf *x509.Certificate) error {
	p.Close()

	clientPub, ok := leaf.PublicKey.(*rsa.PublicKey)
	if !ok {
		return errors.New("client cert key is not RSA")
	}

	tlsCfg := &tls.Config{
		Certificates:         []tls.Certificate{cert},
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
		InsecureSkipVerify:   true,
		MinVersion:           tls.VersionTLS12,
		MaxVersion:           tls.VersionTLS12,
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	if err != nil {
		return fmt.Errorf("dial pairing %s: %w", addr, err)
	}
	peers := conn.ConnectionState().PeerCertificates
	if len(peers) == 0 {
		_ = conn.Close()
		return errors.New("no server certificate presented")
	}
	serverPub, ok := peers[0].PublicKey.(*rsa.PublicKey)
	if !ok {
		_ = conn.Close()
		return errors.New("server cert key is not RSA")
	}
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	// 1. PairingRequest (10)
	pr := map[string]any{
		"service_name": "androidtvremote",
		"client_name":  "MagicRemoteBridge",
	}
	if err := writePoloJSON(conn, 10, pr); err != nil {
		_ = conn.Close()
		return err
	}
	resp, err := readPoloJSON(conn)
	if err != nil || resp.Type != 11 || resp.Status != 200 {
		_ = conn.Close()
		return fmt.Errorf("PairingRequestAck failed: type=%d status=%d err=%v", resp.Type, resp.Status, err)
	}

	// 2. Options (20)
	enc := poloEncoding{Type: 3, SymbolLength: 4}
	opt := map[string]any{
		"input_encodings":  []poloEncoding{enc},
		"output_encodings": []poloEncoding{enc},
		"preferred_role":   1, // ROLE_TYPE_INPUT
	}
	if err := writePoloJSON(conn, 20, opt); err != nil {
		_ = conn.Close()
		return err
	}
	resp, err = readPoloJSON(conn)
	if err != nil || resp.Type != 20 || resp.Status != 200 {
		_ = conn.Close()
		return fmt.Errorf("Options failed: type=%d status=%d err=%v", resp.Type, resp.Status, err)
	}

	// 3. Configuration (30) -> TV displays 4-hex PIN on screen
	cfg := map[string]any{
		"encoding":    enc,
		"client_role": 1, // ROLE_TYPE_INPUT
	}
	if err := writePoloJSON(conn, 30, cfg); err != nil {
		_ = conn.Close()
		return err
	}
	resp, err = readPoloJSON(conn)
	if err != nil || resp.Type != 31 || resp.Status != 200 {
		_ = conn.Close()
		return fmt.Errorf("ConfigurationAck failed: type=%d status=%d err=%v", resp.Type, resp.Status, err)
	}
	_ = conn.SetDeadline(time.Now().Add(2 * time.Minute))

	p.mu.Lock()
	p.conn = conn
	p.clientPub = clientPub
	p.serverPub = serverPub
	p.active = true
	p.mu.Unlock()
	return nil
}

func (p *PairingSession) SubmitPIN(pin string) error {
	pin = strings.TrimSpace(pin)
	rawPin, err := hex.DecodeString(pin)
	if err != nil || len(rawPin) != 2 {
		return errors.New("PIN must be 4 hex characters (e.g. 1A2B)")
	}
	nonce := rawPin[1:]

	p.mu.Lock()
	conn := p.conn
	cPub := p.clientPub
	sPub := p.serverPub
	active := p.active
	p.mu.Unlock()

	if !active || conn == nil {
		return errors.New("no active pairing session; start pairing first")
	}
	defer p.Close()

	h := sha256.New()
	h.Write(cPub.N.Bytes())
	h.Write(big.NewInt(int64(cPub.E)).Bytes())
	h.Write(sPub.N.Bytes())
	h.Write(big.NewInt(int64(sPub.E)).Bytes())
	h.Write(nonce)
	digest := h.Sum(nil)

	sec := map[string]any{
		"secret": base64.StdEncoding.EncodeToString(digest),
	}
	_ = conn.SetDeadline(time.Now().Add(10 * time.Second))
	if err := writePoloJSON(conn, 40, sec); err != nil {
		return err
	}
	resp, err := readPoloJSON(conn)
	if err != nil {
		return fmt.Errorf("read SecretAck: %w", err)
	}
	if resp.Type != 41 || resp.Status != 200 {
		return fmt.Errorf("PIN rejected: type=%d status=%d", resp.Type, resp.Status)
	}
	return nil
}

// VoiceTarget abstracts AtvRemoteService voice/key delivery for testing.
type VoiceTarget interface {
	Status() (connected bool, lastErr string)
	Connect() error
	Disconnect(reason string)
	StartVoice(sampleRate int32) error
	SendVoicePCM(pcm []byte) error
	StopVoice() error
	SendKey(keyCode int32) error
	SetAddr(addr string)
}

// AtvRemoteClient speaks AtvRemoteService v1 binary framing on TLS port 6466.
type AtvRemoteClient struct {
	mu        sync.Mutex
	addr      string
	cert      tls.Certificate
	conn      *tls.Conn
	connected bool
	lastErr   string
}

func NewAtvRemoteClient(addr string, cert tls.Certificate) *AtvRemoteClient {
	return &AtvRemoteClient{
		addr: addr,
		cert: cert,
	}
}

func (c *AtvRemoteClient) SetAddr(addr string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if addr != "" {
		c.addr = addr
	}
}

func (c *AtvRemoteClient) Status() (bool, string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.connected, c.lastErr
}

func (c *AtvRemoteClient) Connect() error {
	c.mu.Lock()
	if c.connected && c.conn != nil {
		c.mu.Unlock()
		return nil
	}
	addr := c.addr
	cert := c.cert
	c.mu.Unlock()

	tlsCfg := &tls.Config{
		Certificates:         []tls.Certificate{cert},
		GetClientCertificate: func(*tls.CertificateRequestInfo) (*tls.Certificate, error) { return &cert, nil },
		InsecureSkipVerify:   true,
		MinVersion:           tls.VersionTLS12,
		MaxVersion:           tls.VersionTLS12,
	}
	dialer := &net.Dialer{Timeout: 3 * time.Second}
	conn, err := tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	if err != nil {
		c.mu.Lock()
		c.lastErr = err.Error()
		c.mu.Unlock()
		return err
	}

	c.mu.Lock()
	if c.conn != nil {
		_ = c.conn.Close()
	}
	c.conn = conn
	c.connected = true
	c.lastErr = ""
	c.mu.Unlock()

	if err := c.sendConfigure(); err != nil {
		c.Disconnect(err.Error())
		return err
	}
	go c.readLoop(conn)
	return nil
}

func (c *AtvRemoteClient) Disconnect(reason string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != nil {
		_ = c.conn.Close()
		c.conn = nil
	}
	c.connected = false
	if reason != "" {
		c.lastErr = reason
	}
}

func (c *AtvRemoteClient) sendPacket(msgType byte, payload []byte) error {
	c.mu.Lock()
	conn := c.conn
	connected := c.connected
	c.mu.Unlock()
	if !connected || conn == nil {
		return errors.New("not connected to AtvRemoteService")
	}
	if len(payload) > 65535 {
		return fmt.Errorf("payload too large: %d", len(payload))
	}
	pkt := make([]byte, 4+len(payload))
	pkt[0] = 0x01
	pkt[1] = msgType
	binary.BigEndian.PutUint16(pkt[2:4], uint16(len(payload)))
	copy(pkt[4:], payload)

	c.mu.Lock()
	defer c.mu.Unlock()
	if c.conn != conn {
		return errors.New("connection replaced")
	}
	_ = conn.SetWriteDeadline(time.Now().Add(3 * time.Second))
	_, err := conn.Write(pkt)
	if err != nil {
		c.connected = false
		c.lastErr = err.Error()
		_ = conn.Close()
		c.conn = nil
	}
	return err
}

func (c *AtvRemoteClient) sendConfigure() error {
	var p [12]byte
	binary.BigEndian.PutUint32(p[0:4], 1920)
	binary.BigEndian.PutUint32(p[4:8], 1080)
	p[8] = 1
	p[9] = 1
	return c.sendPacket(atvMsgConfigure, p[:])
}

func (c *AtvRemoteClient) StartVoice(sampleRate int32) error {
	if err := c.Connect(); err != nil {
		return err
	}
	var cfg [12]byte
	binary.BigEndian.PutUint32(cfg[0:4], uint32(sampleRate))
	binary.BigEndian.PutUint32(cfg[4:8], 16) // CHANNEL_IN_MONO
	binary.BigEndian.PutUint32(cfg[8:12], 2) // ENCODING_PCM_16BIT
	if err := c.sendPacket(atvMsgVoiceConfig, cfg[:]); err != nil {
		return err
	}
	return c.sendPacket(atvMsgVoiceStart, nil)
}

func (c *AtvRemoteClient) SendVoicePCM(pcm []byte) error {
	const maxChunk = 4096
	for off := 0; off < len(pcm); off += maxChunk {
		end := off + maxChunk
		if end > len(pcm) {
			end = len(pcm)
		}
		if err := c.sendPacket(atvMsgVoicePacket, pcm[off:end]); err != nil {
			return err
		}
	}
	return nil
}

func (c *AtvRemoteClient) StopVoice() error {
	return c.sendPacket(atvMsgVoiceStop, nil)
}

func (c *AtvRemoteClient) SendKey(keyCode int32) error {
	if err := c.Connect(); err != nil {
		return err
	}
	var p [16]byte
	binary.BigEndian.PutUint32(p[8:12], 0)
	binary.BigEndian.PutUint32(p[12:16], uint32(keyCode))
	if err := c.sendPacket(atvMsgKeyEvent, p[:]); err != nil {
		return err
	}
	binary.BigEndian.PutUint32(p[8:12], 1)
	return c.sendPacket(atvMsgKeyEvent, p[:])
}

func (c *AtvRemoteClient) readLoop(conn *tls.Conn) {
	stopKa := make(chan struct{})
	defer close(stopKa)
	go func() {
		t := time.NewTicker(10 * time.Second)
		defer t.Stop()
		for {
			select {
			case <-t.C:
				if err := c.sendPacket(atvMsgPong, nil); err != nil {
					return
				}
			case <-stopKa:
				return
			}
		}
	}()

	hdr := make([]byte, 4)
	for {
		_ = conn.SetReadDeadline(time.Time{})
		if _, err := io.ReadFull(conn, hdr); err != nil {
			c.mu.Lock()
			isSame := c.conn == conn
			c.mu.Unlock()
			if isSame {
				c.Disconnect(err.Error())
			}
			return
		}
		msgType := hdr[1]
		plen := int(binary.BigEndian.Uint16(hdr[2:4]))
		if plen > 0 {
			payload := make([]byte, plen)
			if _, err := io.ReadFull(conn, payload); err != nil {
				c.mu.Lock()
				isSame := c.conn == conn
				c.mu.Unlock()
				if isSame {
					c.Disconnect(err.Error())
				}
				return
			}
		}
		if msgType == 0x15 || msgType == 0x14 || msgType == 0x1b || msgType == 0x1e {
			_ = c.sendPacket(atvMsgPong, nil)
		}
	}
}

func detectNonLoopbackIPv4() string {
	ifaces, err := net.Interfaces()
	if err == nil {
		for _, ifc := range ifaces {
			if (ifc.Flags&net.FlagUp) == 0 || (ifc.Flags&net.FlagLoopback) != 0 {
				continue
			}
			addrs, err := ifc.Addrs()
			if err != nil {
				continue
			}
			for _, a := range addrs {
				ipnet, ok := a.(*net.IPNet)
				if !ok {
					continue
				}
				v4 := ipnet.IP.To4()
				if v4 == nil || v4.IsLoopback() || v4.IsLinkLocalUnicast() || v4.String() == atvFakeSourceIP {
					continue
				}
				return v4.String()
			}
		}
	}
	return "127.0.0.1"
}

func ensureLocalSNAT(lanIP string) {
	if runtime.GOOS != "linux" || lanIP == "" || lanIP == "127.0.0.1" {
		return
	}
	_ = exec.Command("ip", "route", "add", "local", atvFakeSourceIP, "dev", "lo").Run()
	check := exec.Command("iptables", "-t", "nat", "-C", "POSTROUTING", "-d", lanIP, "-p", "tcp", "--dport", "6466", "-j", "SNAT", "--to-source", atvFakeSourceIP)
	if check.Run() != nil {
		if err := exec.Command("iptables", "-t", "nat", "-A", "POSTROUTING", "-d", lanIP, "-p", "tcp", "--dport", "6466", "-j", "SNAT", "--to-source", atvFakeSourceIP).Run(); err != nil {
			log.Printf("voice warn: SNAT setup failed: %v", err)
		} else {
			log.Printf("voice: configured SNAT %s -> %s:6466 via %s", lanIP, lanIP, atvFakeSourceIP)
		}
	}
}

type VoiceStatus struct {
	Supported  bool   `json:"voiceSupported"`
	Paired     bool   `json:"voicePaired"`
	Active     bool   `json:"voiceActive"`
	Connected  bool   `json:"voiceStream"`
	AudioBytes uint64 `json:"voiceBytes"`
	LastError  string `json:"voiceError"`
}

// VoiceController coordinates Android TV voice input and Polo pairing for the main bridge daemon.
type VoiceController struct {
	fixedAtvAddr  string
	fixedPairAddr string
	certDir       string

	mu         sync.Mutex
	lastSnatIP string
	activeWS   *WSConn
	idleTimer  *time.Timer
	pairing    *PairingSession
	remote     VoiceTarget

	audioBytes  atomic.Uint64
	voiceActive atomic.Bool
	paired      atomic.Bool
}

func NewVoiceController(certDir, fixedAtvAddr, fixedPairAddr string) *VoiceController {
	return &VoiceController{
		certDir:       certDir,
		fixedAtvAddr:  strings.TrimSpace(fixedAtvAddr),
		fixedPairAddr: strings.TrimSpace(fixedPairAddr),
		pairing:       &PairingSession{},
	}
}

func (v *VoiceController) resolveEndpoints() (atvAddr, pairAddr, lanIP string) {
	lanIP = detectNonLoopbackIPv4()
	atvAddr = v.fixedAtvAddr
	if atvAddr == "" {
		atvAddr = lanIP + ":6466"
	}
	pairAddr = v.fixedPairAddr
	if pairAddr == "" {
		pairAddr = lanIP + ":6467"
	}
	return atvAddr, pairAddr, lanIP
}

func (v *VoiceController) ensureNetworkReady() (atvAddr, pairAddr string) {
	atvAddr, pairAddr, lanIP := v.resolveEndpoints()
	v.mu.Lock()
	needSNAT := runtime.GOOS == "linux" && lanIP != "" && lanIP != "127.0.0.1" && v.lastSnatIP != lanIP
	if needSNAT {
		v.lastSnatIP = lanIP
	}
	remote := v.remote
	v.mu.Unlock()

	if needSNAT {
		ensureLocalSNAT(lanIP)
	}
	if remote != nil {
		remote.SetAddr(atvAddr)
	}
	return atvAddr, pairAddr
}

func (v *VoiceController) Init() error {
	atvAddr, _ := v.ensureNetworkReady()
	cert, _, err := loadOrCreateCert(v.certDir)
	if err != nil {
		return err
	}
	remote := NewAtvRemoteClient(atvAddr, cert)
	v.mu.Lock()
	v.remote = remote
	v.mu.Unlock()

	// Probe pairing once at startup, then disconnect immediately so AtvRemoteService keeps USB mics free.
	if err := remote.Connect(); err != nil {
		log.Printf("voice: initial AtvRemote probe (pairing may be needed): %v", err)
		go v.retryStartupProbe()
	} else {
		v.paired.Store(true)
		remote.Disconnect("")
		log.Printf("voice: verified pairing with AtvRemoteService at %s", atvAddr)
	}
	v.ensureNoStaleAudioPolicy()
	return nil
}

func (v *VoiceController) retryStartupProbe() {
	for i := 0; i < 4; i++ {
		time.Sleep(4 * time.Second)
		if v.paired.Load() || v.voiceActive.Load() {
			return
		}
		atvAddr, _ := v.ensureNetworkReady()
		v.mu.Lock()
		remote := v.remote
		v.mu.Unlock()
		if remote == nil {
			return
		}
		if err := remote.Connect(); err == nil {
			v.paired.Store(true)
			remote.Disconnect("")
			log.Printf("voice: verified pairing with AtvRemoteService at %s (after boot retry)", atvAddr)
			v.ensureNoStaleAudioPolicy()
			return
		}
	}
}

func (v *VoiceController) Close() {
	v.cancelIdleRelease()
	v.mu.Lock()
	pairing := v.pairing
	remote := v.remote
	v.activeWS = nil
	v.mu.Unlock()

	if v.voiceActive.Swap(false) && remote != nil {
		_ = remote.StopVoice()
	}
	if pairing != nil {
		pairing.Close()
	}
	if remote != nil {
		remote.Disconnect("")
	}
	v.ensureNoStaleAudioPolicy()
}

func (v *VoiceController) cancelIdleRelease() {
	v.mu.Lock()
	if v.idleTimer != nil {
		v.idleTimer.Stop()
		v.idleTimer = nil
	}
	v.mu.Unlock()
}

func (v *VoiceController) scheduleIdleRelease(delay time.Duration) {
	v.mu.Lock()
	if v.idleTimer != nil {
		v.idleTimer.Stop()
	}
	remote := v.remote
	v.idleTimer = time.AfterFunc(delay, func() {
		if v.voiceActive.Load() || remote == nil {
			return
		}
		log.Printf("voice: idle release disconnecting from AtvRemoteService")
		remote.Disconnect("")
		time.Sleep(400 * time.Millisecond)
		v.ensureNoStaleAudioPolicy()
	})
	v.mu.Unlock()
}

func (v *VoiceController) ensureNoStaleAudioPolicy() {
	if runtime.GOOS != "linux" || v.voiceActive.Load() {
		return
	}
	v.mu.Lock()
	remote := v.remote
	v.mu.Unlock()
	if remote != nil {
		if connected, _ := remote.Status(); connected {
			return
		}
	}
	out, err := exec.Command("dumpsys", "media.audio_policy").Output()
	if err != nil {
		return
	}
	if bytes.Contains(out, []byte("Audio Policy Mix 1")) || bytes.Contains(out, []byte("AUDIO_DEVICE_IN_REMOTE_SUBMIX\n  - device address: -581846373:ap:0mixr:0")) {
		log.Printf("voice: detected stale AtvRemote AudioPolicy Mix while idle; restarting AtvRemoteService to free mic")
		_ = exec.Command("am", "force-stop", "com.google.android.tv.remote.service").Run()
		time.Sleep(300 * time.Millisecond)
		_ = exec.Command("am", "startservice", "-n", "com.google.android.tv.remote.service/.RemoteService").Run()
	}
}

func (v *VoiceController) Status() VoiceStatus {
	if v == nil {
		return VoiceStatus{}
	}
	v.mu.Lock()
	remote := v.remote
	v.mu.Unlock()
	var connected bool
	var lastErr string
	if remote != nil {
		connected, lastErr = remote.Status()
	}
	return VoiceStatus{
		Supported:  remote != nil,
		Paired:     v.paired.Load() || connected,
		Active:     v.voiceActive.Load(),
		Connected:  connected,
		AudioBytes: v.audioBytes.Load(),
		LastError:  lastErr,
	}
}

func (v *VoiceController) OnWSDisconnect(ws *WSConn) {
	if v == nil || ws == nil {
		return
	}
	v.mu.Lock()
	isOwner := v.activeWS == ws
	if isOwner {
		v.activeWS = nil
	}
	remote := v.remote
	v.mu.Unlock()

	if isOwner && v.voiceActive.Swap(false) {
		if remote != nil {
			_ = remote.StopVoice()
		}
		v.scheduleIdleRelease(2500 * time.Millisecond)
	}
}

func (v *VoiceController) HandlePacket(ws *WSConn, data []byte) bool {
	if len(data) == 0 {
		return false
	}
	switch data[0] {
	case msgVoiceStart, msgVoicePCM, msgVoiceStop, msgVoiceKey:
	default:
		return false
	}

	if v == nil {
		return true
	}
	v.mu.Lock()
	remote := v.remote
	v.mu.Unlock()
	if remote == nil {
		sendWSText(ws, `{"type":"error","error":"voice service not initialized"}`)
		return true
	}

	switch data[0] {
	case msgVoiceStart:
		v.cancelIdleRelease()
		v.ensureNetworkReady()
		sampleRate := int32(16000)
		if len(data) >= 5 {
			sampleRate = int32(binary.LittleEndian.Uint32(data[1:5]))
		}
		log.Printf("voice <- VOICE_START (%d Hz)", sampleRate)
		if err := remote.StartVoice(sampleRate); err != nil {
			log.Printf("voice StartVoice error: %v", err)
			sendWSText(ws, fmt.Sprintf(`{"type":"error","error":%q}`, err.Error()))
			return true
		}
		v.mu.Lock()
		v.activeWS = ws
		v.mu.Unlock()
		v.paired.Store(true)
		v.voiceActive.Store(true)
		sendWSText(ws, `{"type":"voice_started"}`)

	case msgVoicePCM:
		if len(data) <= 1 {
			return true
		}
		pcm := data[1:]
		v.audioBytes.Add(uint64(len(pcm)))
		if err := remote.SendVoicePCM(pcm); err != nil {
			log.Printf("voice SendVoicePCM error: %v", err)
			v.voiceActive.Store(false)
			v.scheduleIdleRelease(500 * time.Millisecond)
			sendWSText(ws, fmt.Sprintf(`{"type":"error","error":%q}`, err.Error()))
		}

	case msgVoiceStop:
		log.Printf("voice <- VOICE_STOP (total bytes=%d)", v.audioBytes.Load())
		v.mu.Lock()
		if v.activeWS == ws {
			v.activeWS = nil
		}
		v.mu.Unlock()
		v.voiceActive.Store(false)
		if err := remote.StopVoice(); err != nil {
			log.Printf("voice StopVoice error: %v", err)
		}
		v.scheduleIdleRelease(2500 * time.Millisecond)
		sendWSText(ws, `{"type":"voice_stopped"}`)

	case msgVoiceKey:
		v.cancelIdleRelease()
		v.ensureNetworkReady()
		if len(data) < 5 {
			return true
		}
		keyCode := int32(binary.BigEndian.Uint32(data[1:5]))
		if err := remote.SendKey(keyCode); err != nil {
			log.Printf("voice SendKey(%d) error: %v", keyCode, err)
		} else {
			v.paired.Store(true)
		}
		if !v.voiceActive.Load() {
			v.scheduleIdleRelease(1500 * time.Millisecond)
		}
	}
	return true
}

func sendWSText(ws *WSConn, msg string) {
	if ws != nil {
		_ = ws.WriteFrame(wsOpText, []byte(msg))
	}
}

func withCORS(w http.ResponseWriter) {
	w.Header().Set("Access-Control-Allow-Origin", "*")
	w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
	w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
}

func writeJSON(w http.ResponseWriter, code int, payload any) {
	withCORS(w)
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(payload)
}

func (v *VoiceController) HandleStatus(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		withCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	st := v.Status()
	writeJSON(w, http.StatusOK, map[string]any{
		"ok":              true,
		"paired":          st.Paired,
		"remoteConnected": st.Paired,
		"streamConnected": st.Connected,
		"voiceActive":     st.Active,
		"audioBytes":      st.AudioBytes,
		"lastError":       st.LastError,
	})
}

func (v *VoiceController) HandlePairStart(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		withCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if v == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "voice bridge disabled"})
		return
	}
	_, pairAddr := v.ensureNetworkReady()
	cert, leaf, err := loadOrCreateCert(v.certDir)
	if err != nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	if err := v.pairing.Start(pairAddr, cert, leaf); err != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "message": "PIN shown on Android TV screen"})
}

func (v *VoiceController) HandlePairPin(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodOptions {
		withCORS(w)
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if v == nil {
		writeJSON(w, http.StatusServiceUnavailable, map[string]any{"ok": false, "error": "voice bridge disabled"})
		return
	}
	var req struct {
		Pin string `json:"pin"`
	}
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "invalid JSON"})
		return
	}
	if err := v.pairing.SubmitPIN(req.Pin); err != nil {
		writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": err.Error()})
		return
	}

	atvAddr, _ := v.ensureNetworkReady()
	cert, _, err := loadOrCreateCert(v.certDir)
	if err == nil {
		v.mu.Lock()
		if v.remote == nil {
			v.remote = NewAtvRemoteClient(atvAddr, cert)
		} else {
			v.remote.SetAddr(atvAddr)
		}
		v.mu.Unlock()
	}

	v.mu.Lock()
	remote := v.remote
	v.mu.Unlock()
	if remote == nil {
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "voice client unavailable"})
		return
	}

	var connErr error
	for i := 0; i < 5; i++ {
		connErr = remote.Connect()
		if connErr == nil {
			break
		}
		time.Sleep(250 * time.Millisecond)
	}
	if connErr != nil {
		writeJSON(w, http.StatusBadGateway, map[string]any{"ok": false, "error": "paired, but connect failed: " + connErr.Error()})
		return
	}
	v.paired.Store(true)
	v.scheduleIdleRelease(300 * time.Millisecond)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "paired": true, "voicePaired": true})
}
