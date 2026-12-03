//go:build linux && (arm || 386 || mips || mipsle)

package main

// inputEvent matches struct input_event on 32-bit Linux kernels.
type inputEvent struct {
	Sec   int32
	Usec  int32
	Type  uint16
	Code  uint16
	Value int32
}
