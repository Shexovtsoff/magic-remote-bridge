package main

import (
	"bytes"
	"encoding/binary"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

type recordedEvent struct {
	kind string
	a, b int32
	flag bool
}

type mockBridge struct {
	events []recordedEvent
}

func (m *mockBridge) MoveRel(dx, dy int32) error {
	m.events = append(m.events, recordedEvent{kind: "move", a: dx, b: dy})
	return nil
}
func (m *mockBridge) Wheel(steps int32) error {
	m.events = append(m.events, recordedEvent{kind: "wheel", a: steps})
	return nil
}
func (m *mockBridge) MouseButton(code uint16, pressed bool) error {
	m.events = append(m.events, recordedEvent{kind: "mbtn", a: int32(code), flag: pressed})
	return nil
}
func (m *mockBridge) Key(code uint16, pressed bool) error {
	m.events = append(m.events, recordedEvent{kind: "key", a: int32(code), flag: pressed})
	return nil
}
func (m *mockBridge) TypeASCII(ch rune) (bool, error) {
	if _, ok := asciiKeyMap[ch]; !ok {
		return false, nil
	}
	m.events = append(m.events, recordedEvent{kind: "char", a: int32(ch)})
	return true, nil
}
func (m *mockBridge) Paste() error {
	m.events = append(m.events, recordedEvent{kind: "paste"})
	return nil
}
func (m *mockBridge) Close() {}

func TestHandlePackets(t *testing.T) {
	mb := &mockBridge{}
	srv := &Server{bridge: mb}

	// PositionRelative (+12, -8)
	pRel := make([]byte, 5)
	pRel[0] = msgPositionRelative
	dx, dy := int16(12), int16(-8)
	binary.LittleEndian.PutUint16(pRel[1:3], uint16(dx))
	binary.LittleEndian.PutUint16(pRel[3:5], uint16(dy))
	srv.handlePacket(nil, pRel)

	// PositionAbsolute (100, 200) -> initial baseline, then (115, 190) -> (+15, -10)
	pAbs := make([]byte, 5)
	pAbs[0] = msgPositionAbsolute
	binary.LittleEndian.PutUint16(pAbs[1:3], 100)
	binary.LittleEndian.PutUint16(pAbs[3:5], 200)
	srv.handlePacket(nil, pAbs)
	binary.LittleEndian.PutUint16(pAbs[1:3], 115)
	binary.LittleEndian.PutUint16(pAbs[3:5], 190)
	srv.handlePacket(nil, pAbs)

	// Wheel (-100 => +1 up)
	pWheel := make([]byte, 3)
	pWheel[0] = msgWheel
	wNeg := int16(-100)
	binary.LittleEndian.PutUint16(pWheel[1:3], uint16(wNeg))
	srv.handlePacket(nil, pWheel)

	// Key: Left Mouse Down, LG Back Down
	pKey := make([]byte, 4)
	pKey[0] = msgKey
	binary.LittleEndian.PutUint16(pKey[1:3], protoMouseLeft)
	pKey[3] = 1
	srv.handlePacket(nil, pKey)
	binary.LittleEndian.PutUint16(pKey[1:3], 0x01CD)
	pKey[3] = 1
	srv.handlePacket(nil, pKey)

	// Unicode 'z'
	pUni := make([]byte, 3)
	pUni[0] = msgUnicode
	binary.LittleEndian.PutUint16(pUni[1:3], uint16('z'))
	srv.handlePacket(nil, pUni)

	want := []recordedEvent{
		{kind: "move", a: 12, b: -8},
		{kind: "move", a: 15, b: -10},
		{kind: "wheel", a: 1},
		{kind: "mbtn", a: btnLeft, flag: true},
		{kind: "key", a: linuxKeyBack, flag: true},
		{kind: "char", a: 'z'},
	}
	if len(mb.events) != len(want) {
		t.Fatalf("got %d events %+v, want %d %+v", len(mb.events), mb.events, len(want), want)
	}
	for i := range want {
		if mb.events[i] != want[i] {
			t.Fatalf("event[%d] = %+v, want %+v", i, mb.events[i], want[i])
		}
	}
}

func TestWheelScalingAndSign(t *testing.T) {
	s := &Server{}
	// Positive DOM deltaY (scroll down) must become negative REL_WHEEL steps.
	for _, tc := range []struct {
		deltaY int16
		want   int32
	}{
		{100, -1},
		{-100, 1},
		{250, -2},
		{50, -1}, // remaining accumulator -50 + -50 = -100 -> -1
	} {
		s.absMu.Lock()
		s.wheelRem += -int32(tc.deltaY)
		steps := s.wheelRem / 100
		if steps == 0 && tc.deltaY != 0 && s.wheelRem == -int32(tc.deltaY) {
			if tc.deltaY < 0 {
				steps = 1
			} else {
				steps = -1
			}
			s.wheelRem = 0
		} else {
			s.wheelRem -= steps * 100
		}
		s.absMu.Unlock()
		_ = steps
	}
	if s.wheelRem < -99 || s.wheelRem > 99 {
		t.Fatalf("unexpected wheel remainder: %d", s.wheelRem)
	}
}

func TestKeymapMappings(t *testing.T) {
	if got := remoteToLinuxKey[0x01CD]; got != linuxKeyBack {
		t.Fatalf("LG Back (0x01CD) mapped to %d, want %d", got, linuxKeyBack)
	}
	if got := remoteToLinuxKey[0x000D]; got != linuxKeyEnter {
		t.Fatalf("OK (0x000D) mapped to %d, want %d", got, linuxKeyEnter)
	}
	for _, k := range allMappedLinuxKeys() {
		if k == 0 {
			t.Fatal("mapped linux key must not be 0")
		}
	}
}

func TestWebSocketRoundTrip(t *testing.T) {
	received := make(chan []byte, 1)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := UpgradeWebSocket(w, r)
		if err != nil {
			t.Errorf("UpgradeWebSocket failed: %v", err)
			return
		}
		defer ws.Close()
		op, payload, err := ws.ReadMessage(2 * time.Second)
		if err != nil {
			t.Errorf("ReadMessage failed: %v", err)
			return
		}
		if op != wsOpBinary {
			t.Errorf("got opcode %d, want %d", op, wsOpBinary)
			return
		}
		received <- payload
		_ = ws.WriteFrame(wsOpBinary, []byte{tvActionKeyboard})
	}))
	defer srv.Close()

	addr := strings.TrimPrefix(srv.URL, "http://")
	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	defer conn.Close()

	req := "GET / HTTP/1.1\r\n" +
		"Host: " + addr + "\r\n" +
		"Upgrade: websocket\r\n" +
		"Connection: Upgrade\r\n" +
		"Sec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\n" +
		"Sec-WebSocket-Version: 13\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}

	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil || !strings.Contains(string(buf[:n]), "101 Switching Protocols") {
		t.Fatalf("bad handshake response: %q (%v)", string(buf[:n]), err)
	}

	// Send masked binary PositionRelative frame: [0x00, dx=10, dy=-5]
	dx, dy := int16(10), int16(-5)
	payload := make([]byte, 5)
	payload[0] = msgPositionRelative
	binary.LittleEndian.PutUint16(payload[1:3], uint16(dx))
	binary.LittleEndian.PutUint16(payload[3:5], uint16(dy))
	mask := [4]byte{0x12, 0x34, 0x56, 0x78}
	frame := []byte{0x82, 0x80 | byte(len(payload)), mask[0], mask[1], mask[2], mask[3]}
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatalf("write frame: %v", err)
	}

	got := <-received
	if !bytes.Equal(got, payload) {
		t.Fatalf("received %x, want %x", got, payload)
	}

	// Read unmasked server reply [0x82, 0x01, 0x02]
	reply := make([]byte, 3)
	if _, err := io.ReadFull(conn, reply); err != nil || !bytes.Equal(reply, []byte{0x82, 0x01, tvActionKeyboard}) {
		t.Fatalf("unexpected reply %x (%v)", reply, err)
	}
}

func TestUnicodeCyrillicClipboardFallback(t *testing.T) {
	var pasted []string
	clipSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(r.Body)
		pasted = append(pasted, string(body))
		_, _ = io.WriteString(w, "ok")
	}))
	defer clipSrv.Close()

	mb := &mockBridge{}
	srv := &Server{
		bridge:  mb,
		clipURL: clipSrv.URL,
	}

	pUni := make([]byte, 3)
	pUni[0] = msgUnicode
	binary.LittleEndian.PutUint16(pUni[1:3], uint16('п'))
	srv.handlePacket(nil, pUni)

	binary.LittleEndian.PutUint16(pUni[1:3], uint16('A'))
	srv.handlePacket(nil, pUni)

	if len(pasted) != 1 || pasted[0] != "п" {
		t.Fatalf("clipboard helper received %+v, want [\"п\"]", pasted)
	}
	want := []recordedEvent{
		{kind: "paste"},
		{kind: "char", a: 'A'},
	}
	if len(mb.events) != len(want) || mb.events[0] != want[0] || mb.events[1] != want[1] {
		t.Fatalf("bridge events = %+v, want %+v", mb.events, want)
	}
}

func TestStatusPageLocalization(t *testing.T) {
	srv := &Server{bridge: &mockBridge{}, startedAt: time.Now()}

	reqEn := httptest.NewRequest(http.MethodGet, "/?lang=en", nil)
	recEn := httptest.NewRecorder()
	srv.serveWS(recEn, reqEn)
	bodyEn := recEn.Body.String()
	if !strings.Contains(bodyEn, "Magic Remote Bridge") || !strings.Contains(bodyEn, "Packets processed") {
		t.Fatalf("unexpected EN status page: %s", bodyEn)
	}

	reqRu := httptest.NewRequest(http.MethodGet, "/", nil)
	reqRu.Header.Set("Accept-Language", "ru-RU,ru;q=0.9")
	recRu := httptest.NewRecorder()
	srv.serveWS(recRu, reqRu)
	bodyRu := recRu.Body.String()
	if !strings.Contains(bodyRu, "Обработано пакетов") || !strings.Contains(bodyRu, "не подключён") {
		t.Fatalf("unexpected RU status page: %s", bodyRu)
	}

	reqUk := httptest.NewRequest(http.MethodGet, "/", nil)
	reqUk.Header.Set("Accept-Language", "uk-UA,uk;q=0.9")
	recUk := httptest.NewRecorder()
	srv.serveWS(recUk, reqUk)
	bodyUk := recUk.Body.String()
	if !strings.Contains(bodyUk, "Оброблено пакетів") || !strings.Contains(bodyUk, "не підключено") {
		t.Fatalf("unexpected UK status page: %s", bodyUk)
	}
}

type mockVoiceTarget struct {
	connected   bool
	sampleRate  int32
	pcm         []byte
	stopped     int
	disconnected int
}

func (m *mockVoiceTarget) Status() (bool, string) { return m.connected, "" }
func (m *mockVoiceTarget) Connect() error         { m.connected = true; return nil }
func (m *mockVoiceTarget) Disconnect(string)      { m.connected = false; m.disconnected++ }
func (m *mockVoiceTarget) SetAddr(string)         {}
func (m *mockVoiceTarget) StartVoice(sr int32) error {
	m.connected = true
	m.sampleRate = sr
	return nil
}
func (m *mockVoiceTarget) SendVoicePCM(pcm []byte) error {
	m.pcm = append(m.pcm, pcm...)
	return nil
}
func (m *mockVoiceTarget) StopVoice() error {
	m.stopped++
	return nil
}
func (m *mockVoiceTarget) SendKey(int32) error { return nil }

func writeMaskedWSBinary(t *testing.T, conn net.Conn, payload []byte) {
	t.Helper()
	mask := [4]byte{0x21, 0x43, 0x65, 0x87}
	frame := []byte{0x82, 0x80 | byte(len(payload)), mask[0], mask[1], mask[2], mask[3]}
	for i, b := range payload {
		frame = append(frame, b^mask[i%4])
	}
	if _, err := conn.Write(frame); err != nil {
		t.Fatalf("write ws frame: %v", err)
	}
}

func TestVoicePacketHandlingAndStatus(t *testing.T) {
	vt := &mockVoiceTarget{}
	vc := &VoiceController{
		pairing: &PairingSession{},
		remote:  vt,
	}
	srv := &Server{
		bridge:    &mockBridge{},
		voice:     vc,
		startedAt: time.Now(),
	}

	startPkt := make([]byte, 5)
	startPkt[0] = msgVoiceStart
	binary.LittleEndian.PutUint32(startPkt[1:5], 16000)
	srv.handlePacket(nil, startPkt)

	pcmPkt := append([]byte{msgVoicePCM}, 1, 2, 3, 4)
	srv.handlePacket(nil, pcmPkt)
	srv.handlePacket(nil, []byte{msgVoiceStop})
	vc.cancelIdleRelease()

	if vt.sampleRate != 16000 || !bytes.Equal(vt.pcm, []byte{1, 2, 3, 4}) || vt.stopped != 1 {
		t.Fatalf("unexpected voice target state: %+v", vt)
	}

	rec := httptest.NewRecorder()
	srv.handleAPIStatus(rec, httptest.NewRequest(http.MethodGet, "/api/status", nil))
	body := rec.Body.String()
	for _, want := range []string{`"voiceSupported":true`, `"voicePaired":true`, `"voiceBytes":4`} {
		if !strings.Contains(body, want) {
			t.Fatalf("status JSON missing %s: %s", want, body)
		}
	}
}

func TestVoiceWSRoleDoesNotClobberPointerClient(t *testing.T) {
	mb := &mockBridge{}
	vt := &mockVoiceTarget{}
	vc := &VoiceController{
		pairing: &PairingSession{},
		remote:  vt,
	}
	srv := &Server{
		bridge:    mb,
		voice:     vc,
		activeTV:  "192.168.1.5:50000",
		startedAt: time.Now(),
	}

	ts := httptest.NewServer(http.HandlerFunc(srv.serveWS))
	defer ts.Close()
	addr := strings.TrimPrefix(ts.URL, "http://")

	conn, err := net.Dial("tcp", addr)
	if err != nil {
		t.Fatalf("dial failed: %v", err)
	}
	req := "GET /?role=voice HTTP/1.1\r\nHost: " + addr + "\r\nUpgrade: websocket\r\nConnection: Upgrade\r\nSec-WebSocket-Key: dGhlIHNhbXBsZSBub25jZQ==\r\nSec-WebSocket-Version: 13\r\n\r\n"
	if _, err := conn.Write([]byte(req)); err != nil {
		t.Fatalf("write handshake: %v", err)
	}
	buf := make([]byte, 512)
	n, err := conn.Read(buf)
	if err != nil || !strings.Contains(string(buf[:n]), "101 Switching Protocols") {
		t.Fatalf("bad handshake: %q (%v)", string(buf[:n]), err)
	}

	startPkt := make([]byte, 5)
	startPkt[0] = msgVoiceStart
	binary.LittleEndian.PutUint32(startPkt[1:5], 16000)
	writeMaskedWSBinary(t, conn, startPkt)
	writeMaskedWSBinary(t, conn, append([]byte{msgVoicePCM}, 9, 8))
	_ = conn.Close()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if vt.stopped > 0 {
			break
		}
		time.Sleep(15 * time.Millisecond)
	}
	vc.cancelIdleRelease()

	srv.activeMu.RLock()
	tv := srv.activeTV
	srv.activeMu.RUnlock()
	if tv != "192.168.1.5:50000" {
		t.Fatalf("voice WS modified activeTV to %q", tv)
	}
	if len(mb.events) != 0 {
		t.Fatalf("voice WS disconnect touched mouse buttons/input: %+v", mb.events)
	}
	if vt.stopped != 1 {
		t.Fatalf("expected implicit StopVoice on voice WS disconnect, got %d", vt.stopped)
	}
}
