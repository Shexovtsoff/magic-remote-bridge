package main

const (
	linuxKeyEsc        = 1
	linuxKey1          = 2
	linuxKey2          = 3
	linuxKey3          = 4
	linuxKey4          = 5
	linuxKey5          = 6
	linuxKey6          = 7
	linuxKey7          = 8
	linuxKey8          = 9
	linuxKey9          = 10
	linuxKey0          = 11
	linuxKeyMinus      = 12
	linuxKeyEqual      = 13
	linuxKeyBackspace  = 14
	linuxKeyTab        = 15
	linuxKeyQ          = 16
	linuxKeyW          = 17
	linuxKeyE          = 18
	linuxKeyR          = 19
	linuxKeyT          = 20
	linuxKeyY          = 21
	linuxKeyU          = 22
	linuxKeyI          = 23
	linuxKeyO          = 24
	linuxKeyP          = 25
	linuxKeyLeftBrace  = 26
	linuxKeyRightBrace = 27
	linuxKeyEnter      = 28
	linuxKeyLeftCtrl   = 29
	linuxKeyA          = 30
	linuxKeyS          = 31
	linuxKeyD          = 32
	linuxKeyF          = 33
	linuxKeyG          = 34
	linuxKeyH          = 35
	linuxKeyJ          = 36
	linuxKeyK          = 37
	linuxKeyL          = 38
	linuxKeySemicolon  = 39
	linuxKeyApostrophe = 40
	linuxKeyGrave      = 41
	linuxKeyLeftShift  = 42
	linuxKeyBackslash  = 43
	linuxKeyZ          = 44
	linuxKeyX          = 45
	linuxKeyC          = 46
	linuxKeyV          = 47
	linuxKeyB          = 48
	linuxKeyN          = 49
	linuxKeyM          = 50
	linuxKeyComma      = 51
	linuxKeyDot        = 52
	linuxKeySlash      = 53
	linuxKeySpace      = 57

	linuxKeyUp          = 103
	linuxKeyPageUp      = 104
	linuxKeyLeft        = 105
	linuxKeyRight       = 106
	linuxKeyDown        = 108
	linuxKeyPageDown    = 109
	linuxKeyMute        = 113
	linuxKeyVolumeDown  = 114
	linuxKeyVolumeUp    = 115
	linuxKeyPower       = 116
	linuxKeyPause       = 119
	linuxKeyStopCD      = 128
	linuxKeyMenu        = 139
	linuxKeyPaste       = 135
	linuxKeyBack        = 158
	linuxKeyNextSong    = 163
	linuxKeyPlayPause   = 164
	linuxKeyPrevSong    = 165
	linuxKeyRewind      = 168
	linuxKeyHome        = 172
	linuxKeyPlay        = 207
	linuxKeyFastForward = 208
)

// MagicRemote protocol key codes (from Cathwyler/MagicRemoteService).
const (
	protoMouseLeft   = 0x0001
	protoMouseRight  = 0x0002
	protoMouseMiddle = 0x0004
	protoBlueButton  = 0x0196 // 406: toggle TV on-screen keyboard
)

var remoteToLinuxKey = map[uint16]uint16{
	0x0008: linuxKeyBackspace, // Backspace
	0x000D: linuxKeyEnter,     // OK / Enter
	0x0013: linuxKeyPlayPause, // Pause
	0x001B: linuxKeyEsc,       // Escape
	0x0021: linuxKeyPageUp,    // Channel Up
	0x0022: linuxKeyPageDown,  // Channel Down
	0x0025: linuxKeyLeft,      // Left
	0x0026: linuxKeyUp,        // Up
	0x0027: linuxKeyRight,     // Right
	0x0028: linuxKeyDown,      // Down
	0x0030: linuxKey0,         // 0
	0x0031: linuxKey1,         // 1
	0x0032: linuxKey2,         // 2
	0x0033: linuxKey3,         // 3
	0x0034: linuxKey4,         // 4
	0x0035: linuxKey5,         // 5
	0x0036: linuxKey6,         // 6
	0x0037: linuxKey7,         // 7
	0x0038: linuxKey8,         // 8
	0x0039: linuxKey9,         // 9
	0x0193: linuxKeyHome,      // Red -> Android Home
	0x0194: linuxKeyMenu,      // Green -> Android Menu
	// 0x0195 Yellow is handled as right mouse click (BTN_RIGHT)
	// 0x0196 Blue toggles the TV virtual keyboard via 0x02 reply
	0x019C: linuxKeyRewind,      // 412: Rewind
	0x019D: linuxKeyStopCD,      // 413: Stop
	0x019F: linuxKeyPlay,        // 415: Play
	0x01A1: linuxKeyFastForward, // 417: Fast-Forward
	0x01CD: linuxKeyBack,        // 461: LG Back -> Android Back
}

type asciiBinding struct {
	code  uint16
	shift bool
}

var asciiKeyMap = map[rune]asciiBinding{
	'a': {linuxKeyA, false}, 'A': {linuxKeyA, true},
	'b': {linuxKeyB, false}, 'B': {linuxKeyB, true},
	'c': {linuxKeyC, false}, 'C': {linuxKeyC, true},
	'd': {linuxKeyD, false}, 'D': {linuxKeyD, true},
	'e': {linuxKeyE, false}, 'E': {linuxKeyE, true},
	'f': {linuxKeyF, false}, 'F': {linuxKeyF, true},
	'g': {linuxKeyG, false}, 'G': {linuxKeyG, true},
	'h': {linuxKeyH, false}, 'H': {linuxKeyH, true},
	'i': {linuxKeyI, false}, 'I': {linuxKeyI, true},
	'j': {linuxKeyJ, false}, 'J': {linuxKeyJ, true},
	'k': {linuxKeyK, false}, 'K': {linuxKeyK, true},
	'l': {linuxKeyL, false}, 'L': {linuxKeyL, true},
	'm': {linuxKeyM, false}, 'M': {linuxKeyM, true},
	'n': {linuxKeyN, false}, 'N': {linuxKeyN, true},
	'o': {linuxKeyO, false}, 'O': {linuxKeyO, true},
	'p': {linuxKeyP, false}, 'P': {linuxKeyP, true},
	'q': {linuxKeyQ, false}, 'Q': {linuxKeyQ, true},
	'r': {linuxKeyR, false}, 'R': {linuxKeyR, true},
	's': {linuxKeyS, false}, 'S': {linuxKeyS, true},
	't': {linuxKeyT, false}, 'T': {linuxKeyT, true},
	'u': {linuxKeyU, false}, 'U': {linuxKeyU, true},
	'v': {linuxKeyV, false}, 'V': {linuxKeyV, true},
	'w': {linuxKeyW, false}, 'W': {linuxKeyW, true},
	'x': {linuxKeyX, false}, 'X': {linuxKeyX, true},
	'y': {linuxKeyY, false}, 'Y': {linuxKeyY, true},
	'z': {linuxKeyZ, false}, 'Z': {linuxKeyZ, true},
	'0': {linuxKey0, false}, ')': {linuxKey0, true},
	'1': {linuxKey1, false}, '!': {linuxKey1, true},
	'2': {linuxKey2, false}, '@': {linuxKey2, true},
	'3': {linuxKey3, false}, '#': {linuxKey3, true},
	'4': {linuxKey4, false}, '$': {linuxKey4, true},
	'5': {linuxKey5, false}, '%': {linuxKey5, true},
	'6': {linuxKey6, false}, '^': {linuxKey6, true},
	'7': {linuxKey7, false}, '&': {linuxKey7, true},
	'8': {linuxKey8, false}, '*': {linuxKey8, true},
	'9': {linuxKey9, false}, '(': {linuxKey9, true},
	' ':  {linuxKeySpace, false},
	'\n': {linuxKeyEnter, false},
	'\t': {linuxKeyTab, false},
	'\b': {linuxKeyBackspace, false},
	'-':  {linuxKeyMinus, false}, '_': {linuxKeyMinus, true},
	'=':  {linuxKeyEqual, false}, '+': {linuxKeyEqual, true},
	'[':  {linuxKeyLeftBrace, false}, '{': {linuxKeyLeftBrace, true},
	']':  {linuxKeyRightBrace, false}, '}': {linuxKeyRightBrace, true},
	';':  {linuxKeySemicolon, false}, ':': {linuxKeySemicolon, true},
	'\'': {linuxKeyApostrophe, false}, '"': {linuxKeyApostrophe, true},
	'`':  {linuxKeyGrave, false}, '~': {linuxKeyGrave, true},
	'\\': {linuxKeyBackslash, false}, '|': {linuxKeyBackslash, true},
	',':  {linuxKeyComma, false}, '<': {linuxKeyComma, true},
	'.':  {linuxKeyDot, false}, '>': {linuxKeyDot, true},
	'/':  {linuxKeySlash, false}, '?': {linuxKeySlash, true},
}

func allMappedLinuxKeys() []uint16 {
	seen := map[uint16]bool{
		linuxKeyLeftShift:  true,
		linuxKeyLeftCtrl:   true,
		linuxKeyPaste:      true,
		linuxKeyMute:       true,
		linuxKeyVolumeDown: true,
		linuxKeyVolumeUp:  true,
		linuxKeyPower:     true,
		linuxKeyPause:     true,
		linuxKeyNextSong:  true,
		linuxKeyPrevSong:  true,
	}
	for _, k := range remoteToLinuxKey {
		seen[k] = true
	}
	for _, b := range asciiKeyMap {
		seen[b.code] = true
	}
	out := make([]uint16, 0, len(seen))
	for k := range seen {
		out = append(out, k)
	}
	return out
}
