package main

import (
	"syscall"
	"testing"
)

func TestCredentialProcessPrivacy(t *testing.T) {
	if err := protectCredentials(); err != nil {
		t.Fatal(err)
	}
	dumpable, _, errno := syscall.RawSyscall6(syscall.SYS_PRCTL, 3, 0, 0, 0, 0, 0)
	var limit syscall.Rlimit
	if err := syscall.Getrlimit(syscall.RLIMIT_CORE, &limit); err != nil {
		t.Fatal(err)
	}
	if errno != 0 || dumpable != 0 || limit.Cur != 0 || limit.Max != 0 {
		t.Fatal(dumpable, errno, limit)
	}
}
