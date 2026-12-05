package main

import (
	"fmt"
	"syscall"
)

func protectCredentials() error {
	if _, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 4, 0, 0, 0, 0, 0); errno != 0 {
		return errno
	}
	return syscall.Setrlimit(syscall.RLIMIT_CORE, &syscall.Rlimit{Cur: 0, Max: 0})
}

func credentialPrivacyReport() (string, error) {
	dumpable, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 3, 0, 0, 0, 0, 0)
	if errno != 0 {
		return "", errno
	}
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil {
		return "", err
	}
	return fmt.Sprintf("Dumpable=%d RLIMIT_CORE=%d,%d\n", dumpable, limit.Cur, limit.Max), nil
}
