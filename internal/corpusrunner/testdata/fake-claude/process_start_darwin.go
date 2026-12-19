package main

import (
	"encoding/binary"
	"fmt"
	"syscall"
	"unsafe"
)

// processStart spells a process's start as the engine does on macOS: the
// kernel's creation time as seconds and microseconds. The fake cannot import the
// engine's code, because a driver build copies this directory into a module of
// its own, so it asks the kernel directly. The creation time is the first field
// of the kernel's process record, a timeval of 64-bit seconds and 32-bit
// microseconds.
func processStart(pid int) (string, error) {
	const darwinSysctl = 202              // SYS___SYSCTL on both supported macOS architectures.
	mib := [4]int32{1, 14, 1, int32(pid)} // CTL_KERN, KERN_PROC, KERN_PROC_PID, the process.
	data := make([]byte, 4096)
	size := uintptr(len(data))
	_, _, errno := syscall.Syscall6(darwinSysctl, uintptr(unsafe.Pointer(&mib[0])), 4, uintptr(unsafe.Pointer(&data[0])), uintptr(unsafe.Pointer(&size)), 0, 0)
	if errno != 0 {
		return "", errno
	}
	if size < 12 {
		return "", fmt.Errorf("process %d: short kernel record", pid)
	}
	return fmt.Sprintf("%d:%d", int64(binary.LittleEndian.Uint64(data[0:8])), int32(binary.LittleEndian.Uint32(data[8:12]))), nil
}
