package throwaway

import (
	"errors"
	"os"
	"strings"
	"syscall"
)

// OpenChild opens one immediate child of a pinned root without following a
// link. os.Root.OpenFile resolves in-root links even with O_NOFOLLOW, so the
// final component goes through the same openat boundary as process.json.
func OpenChild(root *os.Root, name string, flags int) (file *os.File, err error) {
	if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\") {
		return nil, errors.New("one child name required")
	}
	parent, err := root.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() {
		err = errors.Join(err, parent.Close())
		if err != nil && file != nil {
			err = errors.Join(err, file.Close())
			file = nil
		}
	}()
	fd, err := openAt(int(parent.Fd()), name, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}

// openHomeChild is OpenChild for a throwaway home, where nothing on another
// file system is opened (QH25, QE20). A recording set, or the installed Claude
// Code, may lie on a mount of its own, so OpenChild has no such check.
func openHomeChild(root *os.Root, name string, flags int) (*os.File, error) {
	if err := checkHomeDevice(root, name, nil); err != nil {
		return nil, err
	}
	child, err := OpenChild(root, name, flags)
	if err != nil {
		return nil, err
	}
	parent, err := root.Open(".")
	if err != nil {
		return nil, errors.Join(err, child.Close())
	}
	expected, e := fileDevice(parent)
	actual, a := fileDevice(child)
	e = errors.Join(e, parent.Close())
	if e != nil || a != nil || !sameDevice(expected, actual) {
		return nil, errors.Join(errOtherDevice, e, a, child.Close())
	}
	return child, nil
}
