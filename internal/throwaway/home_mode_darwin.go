package throwaway

import (
	"errors"
	"fmt"
	"os"

	"golang.org/x/sys/unix"
)

// chmodHomeEntry changes only the named entry, never a replacement link's target.
func chmodHomeEntry(root *os.Root, name string, mode os.FileMode) (err error) {
	return chmodHomeEntryWith(root, name, mode, nil)
}

func chmodHomeEntryWith(root *os.Root, name string, mode os.FileMode, beforeChange func()) (err error) {
	if err := checkHomeDevice(root, name, nil); err != nil {
		return err
	}
	info, err := root.Lstat(name)
	if err != nil {
		return err
	}
	if info.Mode()&os.ModeSymlink != 0 {
		return errHomeUnreadable
	}
	if name == "." {
		return root.Chmod(name, mode)
	}
	parent, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	if beforeChange != nil {
		beforeChange()
	}
	if err := checkHomeDevice(root, name, nil); err != nil {
		return err
	}
	return unix.Fchmodat(int(parent.Fd()), name, uint32(mode.Perm()), unix.AT_SYMLINK_NOFOLLOW)
}

func homeDescriptorPath(fd uintptr) string { return fmt.Sprintf("/dev/fd/%d", fd) }
