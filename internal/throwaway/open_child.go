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
	defer func() { err = errors.Join(err, parent.Close()) }()
	fd, err := openAt(int(parent.Fd()), name, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	return os.NewFile(uintptr(fd), name), nil
}
