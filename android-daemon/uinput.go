package main

const (
	btnLeft   = 0x110
	btnRight  = 0x111
	btnMiddle = 0x112
)

// InputBridge abstracts virtual mouse and keyboard injection so non-Linux
// platforms can run protocol unit tests without /dev/uinput.
type InputBridge interface {
	MoveRel(dx, dy int32) error
	Wheel(steps int32) error
	MouseButton(code uint16, pressed bool) error
	Key(code uint16, pressed bool) error
	TypeASCII(ch rune) (bool, error)
	Paste() error
	Close()
}
