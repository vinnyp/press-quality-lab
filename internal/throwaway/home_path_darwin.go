package throwaway

import (
	"bytes"
	"os"
	"syscall"
	"unsafe"
)

func homeFilePath(file *os.File) (string, error) {
	var buffer [1024]byte
	_, _, errno := syscall.Syscall(syscall.SYS_FCNTL, file.Fd(), syscall.F_GETPATH, uintptr(unsafe.Pointer(&buffer[0])))
	if errno != 0 {
		return "", os.NewSyscallError("fcntl", errno)
	}
	end := bytes.IndexByte(buffer[:], 0)
	if end < 0 {
		return "", errHomeUnreadable
	}
	return string(buffer[:end]), nil
}
