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
	device    deviceReader
	remaining int
	deadline  time.Time
	now       func() time.Time
}

func removeWalkEntry(parent *os.Root, name string, b *budget) (err error) {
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
	if info.IsDir() {
		if err = restoreMode(parent, name); err != nil {
			return err
		}
		root, openErr := openHomeRoot(parent, name)
		if errors.Is(openErr, os.ErrNotExist) {
			return nil
		}
		if openErr != nil {
			return openErr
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
	return nil
}

func clearOwnedCleanupDirectory(dir *os.File) error { return nil }
