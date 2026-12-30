//go:build !darwin

package throwaway

import (
	"errors"
	"fmt"
	"io"
	"os"
	"time"
)

type budget struct {
	device              deviceReader
	beforeDirectoryOpen func(int, string)
	beforeCleanupOpen   func(int, string)
	beforeCleanupChange func(int, string)
	remaining           int
	deadline            time.Time
	now                 func() time.Time
}

func removeWalkEntry(parent *os.Root, name string, b *budget, expected ...os.FileInfo) (err error) {
	if err = b.check(true); err != nil {
		return err
	}
	if err := checkHomeDevice(parent, name, b.device); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	info, err := parent.Lstat(name)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(expected) > 0 && expected[0] != nil && !os.SameFile(expected[0], info) {
		return errHomeUnreadable
	}
	if info.IsDir() {
		if err = restoreCleanupMode(parent, name, info, b); err != nil {
			return err
		}
		if b.beforeDirectoryOpen != nil {
			b.beforeDirectoryOpen(0, name)
		}
		root, openErr := openHomeRoot(parent, name)
		if errors.Is(openErr, os.ErrNotExist) {
			return nil
		}
		if openErr != nil {
			return openErr
		}
		f, statErr := root.Open(".")
		if statErr != nil {
			return errors.Join(statErr, root.Close())
		}
		actual, statErr := f.Stat()
		statErr = errors.Join(statErr, f.Close())
		if statErr != nil || !os.SameFile(info, actual) {
			return errors.Join(errHomeUnreadable, statErr, root.Close())
		}
		err = removeChildren(root, b)
		err = errors.Join(err, root.Close())
		if err != nil {
			return err
		}
	}
	if err = b.check(false); err != nil {
		return err
	}
	// Only leaves or directories whose children were already removed reach here.
	// In particular, symlinks and special entries are never opened.
	return parent.Remove(name)
}
func removeChildren(root *os.Root, b *budget) (err error) {
	var failures error
	dir, err := root.Open(".")
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, dir.Close()) }()
	for {
		if err = b.check(false); err != nil {
			return err
		}
		entries, readErr := dir.ReadDir(1)
		for _, entry := range entries {
			if err = removeWalkEntry(root, entry.Name(), b); err != nil {
				if !errors.Is(err, errOtherDevice) {
					return errors.Join(failures, err)
				}
				failures = errors.Join(failures, fmt.Errorf("%s: %w", entry.Name(), err))
			}
		}
		if readErr == io.EOF {
			return failures
		}
		if readErr != nil {
			return readErr
		}
	}
}

func prepareRunCleanup(parent *os.Root, name string, expected os.FileInfo, b *budget) error {
	info, err := parent.Lstat(name)
	if err != nil {
		return err
	}
	if expected == nil || !info.IsDir() || !os.SameFile(expected, info) {
		return errHomeUnreadable
	}
	return restoreCleanupMode(parent, name, info, b)
}

// The lookup precedes the seam; the helper pins and compares before chmod.
func restoreCleanupMode(parent *os.Root, name string, expected os.FileInfo, b *budget) error {
	if b.beforeCleanupOpen != nil {
		b.beforeCleanupOpen(0, name)
	}
	return chmodHomeEntryExpectedWith(parent, name, 0700, expected, func() {
		if b.beforeCleanupChange != nil {
			b.beforeCleanupChange(0, name)
		}
	})
}

func clearOwnedCleanupDirectory(dir *os.File) error { return dir.Chmod(0700) }
