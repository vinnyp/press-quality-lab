package throwaway

import (
	"errors"
	"fmt"
	"os"
	"syscall"
)

var errOtherDevice = errors.New("entry is on another file system")

func sameDevice(a, b uint64) bool { return a == b }

type deviceReader func(*os.File) (uint64, error)

func fileDevice(f *os.File) (uint64, error) {
	info, err := f.Stat()
	if err != nil {
		return 0, err
	}
	st, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return 0, errors.New("device metadata unavailable")
	}
	return uint64(st.Dev), nil
}

// Compare against the pinned parent, then validate a metadata descriptor.
// Darwin may deny opening a mode-000 entry; the parent-relative metadata check
// still precedes its no-follow mode reset and the later descriptor check.
func checkHomeDevice(root *os.Root, name string, read deviceReader) (err error) {
	if read == nil {
		read = fileDevice
	}
	parent, err := root.OpenFile(".", metadataOpenFlags, 0)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	expected, err := read(parent)
	if err != nil {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if st, ok := info.Sys().(*syscall.Stat_t); !ok || !sameDevice(uint64(st.Dev), expected) {
		return errOtherDevice
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return nil
	}
	fd, err := openAt(int(parent.Fd()), name, metadataOpenFlags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if errors.Is(err, os.ErrPermission) {
		return nil
	}
	if err != nil {
		return err
	}
	child := os.NewFile(uintptr(fd), name)
	defer func() { err = errors.Join(err, child.Close()) }()
	actual, err := read(child)
	if err != nil {
		return err
	}
	if !sameDevice(actual, expected) {
		return fmt.Errorf("%s: %w", name, errOtherDevice)
	}
	return nil
}
