package testexecfile

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestWriteHoldsForkLockAndReleasesOnError(t *testing.T) {
	want := errors.New("synthetic write failure")
	err := withForkLock(func() error {
		if syscall.ForkLock.TryLock() {
			syscall.ForkLock.Unlock()
			t.Error("a fork could inherit the writable descriptor")
		}
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("write error=%v", err)
	}
	if !syscall.ForkLock.TryLock() {
		t.Fatal("write retained the fork lock")
	}
	syscall.ForkLock.Unlock()
}

func TestWriteFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "program")
	want := []byte("#!/bin/sh\nexit 0\n")
	if err := WriteFile(path, want, 0700); err != nil {
		t.Fatal(err)
	}
	got, err := os.ReadFile(path)
	if err != nil || string(got) != string(want) {
		t.Fatalf("bytes=%q error=%v", got, err)
	}
	info, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("mode=%v", info.Mode())
	}
	if err := WriteFile(filepath.Join(path, "absent"), nil, 0700); err == nil {
		t.Fatal("write through a regular file succeeded")
	}
}
