// Package throwaway owns per-run workspace creation and bounded cleanup.
// Callers must end subject processes before cleanup. Darwin cleanup uses
// parent-relative no-follow operations for flags, ACLs, modes and removal.
package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// MaxWalkEntries bounds metadata work, including the workspace directory.
const MaxWalkEntries = 100000

// MaxWalkDuration bounds elapsed walk time between filesystem operations.
const MaxWalkDuration = 30 * time.Second

var ErrEntryLimit = errors.New("throwaway entry limit reached")
var ErrTimeLimit = errors.New("throwaway time limit reached")

// Workspace is a private directory. Its path remains available after failure
// so the exit funnel can report it and a subsequent sweep can retry removal.
type Workspace struct {
	publication     *os.Root
	engineDirectory *os.File
	parent          *Workspace
	path            string
	device          uint64
	identity        os.FileInfo
	mu              sync.Mutex
	owner           Process
	groups          []Process
	started         bool
	closing         bool
	removed         bool
	PathCreated     func(string)
}

// Create makes a mode-0700 workspace below the caller's chosen parent.
func Create(parent string) (*Workspace, error) {
	path, err := os.MkdirTemp(parent, "pql-run-")
	if err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	identity, identityErr := f.Stat()
	device, statErr := fileDevice(f)
	if err := errors.Join(identityErr, statErr, f.Close()); err != nil {
		return nil, errors.Join(err, os.Remove(path))
	}
	return &Workspace{path: path, device: device, identity: identity}, nil
}
func (w *Workspace) Path() string { return w.path }

// Remove returns any incomplete cleanup as an error (QE20, errata E-11).
// The caller must turn that error into exit 70, even after a verdict exists.
func (w *Workspace) Remove() (err error) {
	if w.removed {
		if _, e := os.Lstat(w.path); errors.Is(e, os.ErrNotExist) {
			return nil
		}
	}
	if w.engineDirectory != nil {
		defer func() { err = errors.Join(err, w.engineDirectory.Close()); w.engineDirectory = nil }()
	}
	err = w.remove(&budget{remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now})
	if w.publication != nil {
		err = errors.Join(err, w.publication.Close())
		w.publication = nil
	}
	if err == nil {
		w.removed = true
	}
	return err
}

func (b *budget) check(entry bool) error {
	if !b.now().Before(b.deadline) {
		return ErrTimeLimit
	}
	if entry {
		if b.remaining <= 0 {
			return ErrEntryLimit
		}
		b.remaining--
	}
	return nil
}
func restoreMode(root *os.Root, name string) error { return chmodHomeEntry(root, name, 0700) }
func (w *Workspace) remove(b *budget) (err error) {
	defer func() {
		if err != nil {
			err = fmt.Errorf("remove workspace %q: %w", w.path, err)
		}
	}()
	var parent *os.Root
	if w.parent != nil {
		parent, err = w.parent.openRoot()
	} else {
		parent, err = os.OpenRoot(filepath.Dir(w.path))
	}
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	f, err := parent.OpenFile(".", metadataOpenFlags, 0)
	if err != nil {
		return err
	}
	device, statErr := fileDevice(f)
	if err := errors.Join(statErr, f.Close()); err != nil {
		return err
	}
	if w.device != 0 && !sameDevice(w.device, device) {
		return errOtherDevice
	}
	if err := prepareRunCleanup(parent, filepath.Base(w.path), w.identity, b); err != nil {
		if w.parent != nil && errors.Is(err, os.ErrNotExist) {
			return nil
		}
		return err
	}
	return removeEntry(parent, filepath.Base(w.path), b, w.identity)
}

// RecordPath reports a newly made run artifact when collection is instrumented.
func (w *Workspace) RecordPath(path string) {
	if w.PathCreated != nil {
		w.PathCreated(path)
	}
}

// EnginePath pins the run directory for engine bookkeeping after subject starts.
// Subject homes continue to require identity checks against the original name.
func (w *Workspace) EnginePath() (string, error) {
	if w.engineDirectory == nil {
		root, err := w.openRoot()
		if err != nil {
			return "", err
		}
		f, err := root.Open(".")
		err = errors.Join(err, root.Close())
		if err != nil {
			if f != nil {
				err = errors.Join(err, f.Close())
			}
			return "", err
		}
		w.engineDirectory = f
	}
	return homeDescriptorPath(w.engineDirectory.Fd()), nil
}
