package throwaway

import (
	"encoding/binary"
	"fmt"
	"os"
	"syscall"
	"unsafe"

	"golang.org/x/sys/unix"
)

func relayACL(file *os.File) error {
	attrs := unix.Attrlist{Bitmapcount: 5, Commonattr: unix.ATTR_CMN_EXTENDED_SECURITY}
	var buf [4096]byte
	//lint:ignore SA1019 x/sys has no descriptor getattrlist wrapper.
	_, _, errno := syscall.Syscall6(unix.SYS_FGETATTRLIST, file.Fd(), uintptr(unsafe.Pointer(&attrs)), uintptr(unsafe.Pointer(&buf[0])), uintptr(len(buf)), 0, 0)
	if errno != 0 {
		return errno
	}
	// An empty extended-security attribute has a zero-length attrreference.
	if binary.LittleEndian.Uint32(buf[8:12]) != 0 {
		return fmt.Errorf("relay extended ACL")
	}
	return nil
}
