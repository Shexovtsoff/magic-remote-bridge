//go:build !linux

package main

import "errors"

type noopBridge struct{}

func NewUInputBridge() (InputBridge, error) {
	return nil, errors.New("uinput is only supported on linux")
}

func (noopBridge) MoveRel(dx, dy int32) error               { return nil }
func (noopBridge) Wheel(steps int32) error                  { return nil }
func (noopBridge) MouseButton(code uint16, pressed bool) error { return nil }
func (noopBridge) Key(code uint16, pressed bool) error         { return nil }
func (noopBridge) TypeASCII(ch rune) (bool, error)          { return false, nil }
func (noopBridge) Paste() error                             { return nil }
func (noopBridge) Close()                                   {}
