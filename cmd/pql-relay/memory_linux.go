//go:build linux

package main

import "syscall"

func protectMemory() error {
	if err := syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{}); err != nil {
		return err
	}
	const setDumpable = 4
	_, _, errno := syscall.Syscall6(syscall.SYS_PRCTL, setDumpable, 0, 0, 0, 0, 0)
	if errno != 0 {
		return errno
	}
	return nil
}
