//go:build linux

package main

import (
	"encoding/binary"
	"fmt"
	"os"
	"sync"
	"syscall"
	"time"
	"unsafe"
)

const (
	evSyn = 0x00
	evKey = 0x01
	evRel = 0x02

	synReport = 0x00

	relX     = 0x00
	relY     = 0x01
	relWheel = 0x08

	busUSB = 0x03

	uiDevCreate  = 0x5501
	uiDevDestroy = 0x5502
	uiSetEvbit   = 0x40045564
	uiSetKeybit  = 0x40045565
	uiSetRelbit  = 0x40045566
)

type inputID struct {
	Bustype uint16
	Vendor  uint16
	Product uint16
	Version uint16
}

// uinputUserDev matches struct uinput_user_dev (1116 bytes).
type uinputUserDev struct {
	Name         [80]byte
	ID           inputID
	FFEffectsMax uint32
	Absmax       [64]int32
	Absmin       [64]int32
	Absfuzz      [64]int32
	Absflat      [64]int32
}

// UInputBridge owns separate virtual mouse and keyboard uinput devices so
// Android EventHub classifies the pointer strictly as a mouse cursor.
type UInputBridge struct {
	mu       sync.Mutex
	mouse    *os.File
	keyboard *os.File
}

func ioctl(fd uintptr, req uintptr, val uintptr) error {
	_, _, errno := syscall.Syscall(syscall.SYS_IOCTL, fd, req, val)
	if errno != 0 {
		return errno
	}
	return nil
}

func openUInputDevice(name string, vendor, product uint16, relAxes []uint16, keys []uint16) (*os.File, error) {
	f, err := os.OpenFile("/dev/uinput", os.O_WRONLY|syscall.O_NONBLOCK, 0)
	if err != nil {
		return nil, fmt.Errorf("open /dev/uinput: %w", err)
	}
	cleanup := func(err error) (*os.File, error) {
		_ = f.Close()
		return nil, err
	}

	fd := f.Fd()
	if len(relAxes) > 0 {
		if err := ioctl(fd, uiSetEvbit, evRel); err != nil {
			return cleanup(fmt.Errorf("UI_SET_EVBIT EV_REL: %w", err))
		}
		for _, axis := range relAxes {
			if err := ioctl(fd, uiSetRelbit, uintptr(axis)); err != nil {
				return cleanup(fmt.Errorf("UI_SET_RELBIT %d: %w", axis, err))
			}
		}
	}

	if len(keys) > 0 {
		if err := ioctl(fd, uiSetEvbit, evKey); err != nil {
			return cleanup(fmt.Errorf("UI_SET_EVBIT EV_KEY: %w", err))
		}
		for _, key := range keys {
			if err := ioctl(fd, uiSetKeybit, uintptr(key)); err != nil {
				return cleanup(fmt.Errorf("UI_SET_KEYBIT %d: %w", key, err))
			}
		}
	}

	var dev uinputUserDev
	copy(dev.Name[:], name)
	dev.ID = inputID{
		Bustype: busUSB,
		Vendor:  vendor,
		Product: product,
		Version: 1,
	}

	if _, err := f.Write((*[unsafe.Sizeof(dev)]byte)(unsafe.Pointer(&dev))[:]); err != nil {
		return cleanup(fmt.Errorf("write uinput_user_dev: %w", err))
	}
	if err := ioctl(fd, uiDevCreate, 0); err != nil {
		return cleanup(fmt.Errorf("UI_DEV_CREATE: %w", err))
	}
	return f, nil
}

// NewUInputBridge creates the virtual mouse and virtual keyboard devices.
func NewUInputBridge() (InputBridge, error) {
	mouse, err := openUInputDevice(
		"MagicRemoteBridgeMouse",
		0x1209,
		0x4d52,
		[]uint16{relX, relY, relWheel},
		[]uint16{btnLeft, btnRight, btnMiddle},
	)
	if err != nil {
		return nil, fmt.Errorf("create virtual mouse: %w", err)
	}

	kbd, err := openUInputDevice(
		"MagicRemoteBridgeKeyboard",
		0x1209,
		0x4d53,
		nil,
		allMappedLinuxKeys(),
	)
	if err != nil {
		_ = ioctl(mouse.Fd(), uiDevDestroy, 0)
		_ = mouse.Close()
		return nil, fmt.Errorf("create virtual keyboard: %w", err)
	}

	return &UInputBridge{
		mouse:    mouse,
		keyboard: kbd,
	}, nil
}

func (b *UInputBridge) Close() {
	b.mu.Lock()
	defer b.mu.Unlock()
	for _, f := range []*os.File{b.mouse, b.keyboard} {
		if f != nil {
			_ = ioctl(f.Fd(), uiDevDestroy, 0)
			_ = f.Close()
		}
	}
	b.mouse = nil
	b.keyboard = nil
}

func writeEvent(f *os.File, evType, code uint16, value int32) error {
	ev := inputEvent{
		Type:  evType,
		Code:  code,
		Value: value,
	}
	return binary.Write(f, binary.LittleEndian, &ev)
}

func (b *UInputBridge) MoveRel(dx, dy int32) error {
	if dx == 0 && dy == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if dx != 0 {
		if err := writeEvent(b.mouse, evRel, relX, dx); err != nil {
			return err
		}
	}
	if dy != 0 {
		if err := writeEvent(b.mouse, evRel, relY, dy); err != nil {
			return err
		}
	}
	return writeEvent(b.mouse, evSyn, synReport, 0)
}

func (b *UInputBridge) Wheel(steps int32) error {
	if steps == 0 {
		return nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := writeEvent(b.mouse, evRel, relWheel, steps); err != nil {
		return err
	}
	return writeEvent(b.mouse, evSyn, synReport, 0)
}

func (b *UInputBridge) MouseButton(code uint16, pressed bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	val := int32(0)
	if pressed {
		val = 1
	}
	if err := writeEvent(b.mouse, evKey, code, val); err != nil {
		return err
	}
	return writeEvent(b.mouse, evSyn, synReport, 0)
}

func (b *UInputBridge) Key(code uint16, pressed bool) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	val := int32(0)
	if pressed {
		val = 1
	}
	if err := writeEvent(b.keyboard, evKey, code, val); err != nil {
		return err
	}
	return writeEvent(b.keyboard, evSyn, synReport, 0)
}

func (b *UInputBridge) TypeASCII(ch rune) (bool, error) {
	binding, ok := asciiKeyMap[ch]
	if !ok {
		return false, nil
	}
	b.mu.Lock()
	defer b.mu.Unlock()
	if binding.shift {
		if err := emitKeySync(b.keyboard, linuxKeyLeftShift, 1); err != nil {
			return true, err
		}
	}
	if err := emitKeySync(b.keyboard, binding.code, 1); err != nil {
		return true, err
	}
	if err := emitKeySync(b.keyboard, binding.code, 0); err != nil {
		return true, err
	}
	if binding.shift {
		if err := emitKeySync(b.keyboard, linuxKeyLeftShift, 0); err != nil {
			return true, err
		}
	}
	return true, nil
}

// Paste injects Ctrl+V into the active Android text field after clipboard update.
func (b *UInputBridge) Paste() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := emitKeySync(b.keyboard, linuxKeyLeftCtrl, 1); err != nil {
		return err
	}
	time.Sleep(5 * time.Millisecond)
	if err := emitKeySync(b.keyboard, linuxKeyV, 1); err != nil {
		_ = emitKeySync(b.keyboard, linuxKeyLeftCtrl, 0)
		return err
	}
	if err := emitKeySync(b.keyboard, linuxKeyV, 0); err != nil {
		_ = emitKeySync(b.keyboard, linuxKeyLeftCtrl, 0)
		return err
	}
	time.Sleep(5 * time.Millisecond)
	if err := emitKeySync(b.keyboard, linuxKeyLeftCtrl, 0); err != nil {
		return err
	}
	// Let the foreground Android app read the clipboard before the next non-ASCII paste.
	time.Sleep(30 * time.Millisecond)
	return nil
}

func emitKeySync(f *os.File, code uint16, val int32) error {
	if err := writeEvent(f, evKey, code, val); err != nil {
		return err
	}
	return writeEvent(f, evSyn, synReport, 0)
}
