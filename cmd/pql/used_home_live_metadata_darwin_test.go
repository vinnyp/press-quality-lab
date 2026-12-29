//go:build scripted

package main_test

import (
	"golang.org/x/sys/unix"
	"os"
	"path/filepath"
	"syscall"
	"testing"
	"unsafe"
)

func liveProofClearMetadata(t *testing.T, name string) {
	t.Helper()
	parent, err := unix.Open(filepath.Dir(name), unix.O_RDONLY|unix.O_DIRECTORY|unix.O_NOFOLLOW|unix.O_CLOEXEC, 0)
	if os.IsNotExist(err) {
		return
	}
	if err != nil {
		t.Error(err)
		return
	}
	defer func() {
		if err := unix.Close(parent); err != nil {
			t.Error(err)
		}
	}()
	path, err := unix.BytePtrFromString(filepath.Base(name))
	if err != nil {
		t.Error(err)
		return
	}
	acl := struct {
		Offset int32
		Length uint32
		Magic  uint32
		Owner  [16]byte
		Group  [16]byte
		Count  uint32
		Flags  uint32
	}{Offset: 8, Length: 44, Magic: 0x012cc16d, Count: 0xffffffff}
	flags := uint32(0)
	for _, attr := range []struct {
		bit  uint32
		data unsafe.Pointer
		size uintptr
	}{{unix.ATTR_CMN_FLAGS, unsafe.Pointer(&flags), unsafe.Sizeof(flags)}, {unix.ATTR_CMN_EXTENDED_SECURITY, unsafe.Pointer(&acl), unsafe.Sizeof(acl)}} {
		attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: attr.bit}
		//lint:ignore SA1019 x/sys has no setattrlistat wrapper; test cleanup must work without list or readattr.
		_, _, errno := syscall.Syscall6(unix.SYS_SETATTRLISTAT, uintptr(parent), uintptr(unsafe.Pointer(path)), uintptr(unsafe.Pointer(&attrs)), uintptr(attr.data), attr.size, unix.FSOPT_NOFOLLOW)
		if errno != 0 && !os.IsNotExist(errno) {
			t.Error(errno)
		}
	}
}
