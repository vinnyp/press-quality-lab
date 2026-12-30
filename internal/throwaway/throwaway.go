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
	// identityDirectory prevents reuse of the recorded inode until cleanup ends.
	identityDirectory *os.File
	// lifetime serializes registration and removal across the whole tree.
	lifetime        *sync.Mutex
	children        map[*Workspace]struct{}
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
	if err := errors.Join(identityErr, statErr); err != nil {
		return nil, errors.Join(err, f.Close(), os.Remove(path))
	}
	return &Workspace{path: path, device: device, identity: identity, identityDirectory: f, lifetime: &sync.Mutex{}}, nil
}
func (w *Workspace) Path() string { return w.path }

// Remove returns any incomplete cleanup as an error (QE20, errata E-11).
// The caller must turn that error into exit 70, even after a verdict exists.
func (w *Workspace) Remove() (err error) {
	w.lifetime.Lock()
	defer w.lifetime.Unlock()
	if w.removed || w.identity == nil {
		if _, e := os.Lstat(w.path); errors.Is(e, os.ErrNotExist) {
			return nil
		}
	}
	err = w.remove(&budget{remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now})
	if w.publication != nil {
		err = errors.Join(err, w.publication.Close())
		w.publication = nil
	}
	if w.engineDirectory != nil {
		err = errors.Join(err, w.engineDirectory.Close())
		w.engineDirectory = nil
	}
	if err == nil {
		w.removed = true
		if _, e := os.Lstat(w.path); errors.Is(e, os.ErrNotExist) {
			// The number may be reused from here on, so nothing may match it again.
			w.identity = nil
			err = errors.Join(err, w.closeIdentities())
		} else {
			// A kept started-sets list leaves the directory, so its number stays held.
			err = errors.Join(err, w.closeChildren())
		}
		if w.parent != nil {
			delete(w.parent.children, w)
		}
	}
	return err
}

// closeChildren runs with the tree's lifetime lock held.
func (w *Workspace) closeChildren() error {
	var err error
	for child := range w.children {
		err = errors.Join(err, child.closeIdentities())
	}
	w.children = nil
	return err
}

// closeIdentities runs with the tree's lifetime lock held. Descendants whose
// callers retained only a path still release their descriptors at parent cleanup.
func (w *Workspace) closeIdentities() error {
	err := w.closeChildren()
	if w.identityDirectory != nil {
		err = errors.Join(err, w.identityDirectory.Close())
		w.identityDirectory = nil
	}
	w.identity = nil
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
