package throwaway

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
)

// removeEntry keeps the publication recoverable if the last unlink fails.
// The directory descriptor pins the original workspace through replacements;
// recovery can never write into a symlink's destination.
func removeEntry(parent *os.Root, name string, b *budget, expected ...os.FileInfo) (err error) {
	root, openErr := openHomeRoot(parent, name)
	if openErr != nil {
		if len(expected) > 0 && expected[0] != nil {
			return openErr
		}
		return removeWalkEntry(parent, name, b)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if len(expected) > 0 && expected[0] != nil {
		f, e := root.Open(".")
		if e != nil {
			return e
		}
		actual, e := f.Stat()
		e = errors.Join(e, f.Close())
		if e != nil || !os.SameFile(expected[0], actual) {
			return errors.Join(errHomeUnreadable, e)
		}
	}

	dir, openErr := root.OpenFile(".", os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if openErr != nil {
		return openErr
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	data, readErr := readPublication(root)
	if readErr != nil && !errors.Is(readErr, os.ErrNotExist) && !errors.Is(readErr, errNotRegular) {
		return readErr
	}
	// QL55's durable list is the sole exception to disposable run cleanup.
	if info, e := root.Lstat("started-sets.json"); e == nil && info.Mode().IsRegular() {
		if e := clearOwnedCleanupDirectory(dir); e != nil {
			return e
		}
		entries, e := dir.ReadDir(-1)
		if e != nil {
			return e
		}
		var failures error
		for _, entry := range entries {
			if entry.Name() == "started-sets.json" || entry.Name() == "process.json" && entry.Type().IsRegular() {
				continue
			}
			if e = removeWalkEntry(root, entry.Name(), b); e != nil {
				failures = errors.Join(failures, fmt.Errorf("%s: %w", entry.Name(), e))
				if errors.Is(e, ErrEntryLimit) || errors.Is(e, ErrTimeLimit) {
					return failures
				}
			}
		}
		return failures
	}
	info, statErr := dir.Stat()
	if statErr != nil {
		return statErr
	}
	err = removeWalkEntry(parent, name, b, info)
	if err != nil && len(data) > 0 {
		fd, restoreErr := openAt(int(dir.Fd()), ".process-pending", syscall.O_WRONLY|syscall.O_CREAT|syscall.O_EXCL|syscall.O_NOFOLLOW|syscall.O_CLOEXEC, 0600)
		if errors.Is(restoreErr, os.ErrExist) {
			return err
		}
		if restoreErr == nil {
			f := os.NewFile(uintptr(fd), ".process-pending")
			_, restoreErr = f.Write(data)
			if restoreErr == nil {
				restoreErr = f.Sync()
			}
			restoreErr = errors.Join(restoreErr, f.Close())
		}
		if restoreErr == nil {
			restoreErr = renameAt(int(dir.Fd()), ".process-pending", "process.json")
		}
		if restoreErr != nil {
			restoreErr = errors.Join(restoreErr, unlinkAt(int(dir.Fd()), ".process-pending"))
		}
		err = errors.Join(err, restoreErr)
	}
	return err
}

var errNotRegular = errors.New("publication is not a bounded regular file")

// Lstat refuses special entries before open; no-follow and nonblocking open
// plus descriptor validation also refuse replacements during that race.
func readPublication(root *os.Root) ([]byte, error) {
	return readPublicationWith(root, nil)
}

// beforeOpen is a test seam for replacement after the no-follow metadata check.
func readPublicationWith(root *os.Root, beforeOpen func()) (data []byte, err error) {
	if err := checkHomeDevice(root, "process.json", nil); err != nil {
		return nil, err
	}
	parent, err := root.OpenFile(".", os.O_RDONLY|syscall.O_DIRECTORY|syscall.O_NOFOLLOW, 0)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	info, err := root.Lstat("process.json")
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || info.Size() > 4096 {
		return nil, errNotRegular
	}
	if beforeOpen != nil {
		beforeOpen()
	}
	// A FIFO can be renamed over process.json after Lstat; O_NONBLOCK keeps
	// that open bounded until fstat refuses the replacement descriptor.
	fd, err := openAt(int(parent.Fd()), "process.json", syscall.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK|syscall.O_CLOEXEC, 0)
	if err != nil {
		return nil, err
	}
	f := os.NewFile(uintptr(fd), "process.json")
	expected, parentErr := fileDevice(parent)
	actual, deviceErr := fileDevice(f)
	if parentErr != nil || deviceErr != nil || !sameDevice(expected, actual) {
		return nil, errors.Join(errOtherDevice, parentErr, deviceErr, f.Close())
	}
	info, err = f.Stat()
	if err == nil && (!info.Mode().IsRegular() || info.Size() > 4096) {
		err = errNotRegular
	}
	if err == nil {
		data, err = io.ReadAll(io.LimitReader(f, 4097))
	}
	return data, errors.Join(err, f.Close())
}
