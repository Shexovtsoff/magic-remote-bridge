//go:build linux && !(arm || 386 || mips || mipsle)

package main

// inputEvent matches struct input_event on 64-bit Linux kernels.
type inputEvent struct {
	Sec   int64
	Usec  int64
	Type  uint16
	Code  uint16
	Value int32
}
