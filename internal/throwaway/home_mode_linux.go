package throwaway

import (
	"errors"
	"fmt"
	"os"
)

// O_PATH can pin a mode-000 entry without reading it. The proc descriptor
// references that inode after a rename; a link descriptor is refused by fstat.
func chmodHomeEntry(root *os.Root, name string, mode os.FileMode) (err error) {
	return chmodHomeEntryWith(root, name, mode, nil)
}

func chmodHomeEntryWith(root *os.Root, name string, mode os.FileMode, beforeChange func()) (err error) {
	return chmodHomeEntryExpectedWith(root, name, mode, nil, beforeChange)
}

// An expected identity must match the pinned inode before its mode is changed.
func chmodHomeEntryExpectedWith(root *os.Root, name string, mode os.FileMode, expected os.FileInfo, beforeChange func()) (err error) {
	if err := checkHomeDevice(root, name, nil); err != nil {
		return err
	}
	if name == "." {
		return root.Chmod(name, mode)
	}
	f, err := openHomeChild(root, name, 0x200000) // Linux O_PATH; syscall omits it on amd64.
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	info, err := f.Stat()
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 || expected != nil && !os.SameFile(expected, info) {
		return errHomeUnreadable
	}
	if beforeChange != nil {
		beforeChange()
	}
	return os.Chmod(homeDescriptorPath(f.Fd()), mode)
}

func homeDescriptorPath(fd uintptr) string { return fmt.Sprintf("/proc/self/fd/%d", fd) }
