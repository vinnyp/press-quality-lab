package throwaway

import (
	"crypto/sha256"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"syscall"
)

// LiveHome copies a seed and creates missing XDG directories and empty temporary
// storage. Runbooks retain the returned path across their steps.
func (w *Workspace) LiveHome(seed string) (_ string, err error) {
	parent, err := w.temporaryDirectory()
	if err != nil {
		return "", err
	}
	home := filepath.Join(parent, "home")
	if seed == "" {
		var root *os.Root
		root, err = makeHomeRoot(home, w)
		if err == nil {
			err = root.Close()
		}
	} else {
		err = CopySeed(seed, home, w)
	}
	if err != nil {
		return "", err
	}
	if err := PrepareLiveHome(home, w); err != nil {
		return "", err
	}
	w.RecordPath(home)
	return home, nil
}

// PrepareLiveHome creates missing XDG directories and a new empty temporary directory.
func PrepareLiveHome(home string, workspace *Workspace) (err error) {
	root, err := makeHomeRoot(home, workspace)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range []string{".config", ".local/share", ".cache", ".local/state"} {
		if err := root.MkdirAll(name, 0700); err != nil {
			return err
		}
	}
	if err := root.Mkdir(".pql-tmp", 0700); err != nil {
		return err
	}
	return nil
}

// LiveCopy is a private staging file; Changed never repairs it.
type LiveCopy struct {
	Path string
	Sum  [32]byte
}

// StageLive resolves links within the required declared subject directory.
func (w *Workspace) StageLive(source string, executable bool, directory string) (c LiveCopy, err error) {
	if directory == "" {
		return c, fmt.Errorf("declared directory required")
	}
	dir, err := w.temporaryDirectory()
	if err != nil {
		return c, err
	}
	directory, err = filepath.EvalSymlinks(directory)
	if err != nil {
		return c, err
	}
	source, err = filepath.EvalSymlinks(source)
	if err != nil {
		return c, err
	}
	relative, err := filepath.Rel(directory, source)
	if err != nil || !filepath.IsLocal(relative) {
		return c, fmt.Errorf("staging source outside declared directory")
	}
	root, err := os.OpenRoot(directory)
	if err != nil {
		return c, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	resolved, err := root.Lstat(relative)
	if err != nil {
		return c, err
	}
	if !resolved.Mode().IsRegular() {
		return c, fmt.Errorf("staging source is not regular")
	}
	in, err := root.OpenFile(relative, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return c, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	info, err := in.Stat()
	if err != nil {
		return c, err
	}
	if !info.Mode().IsRegular() {
		return c, fmt.Errorf("staging source is not regular")
	}
	return w.stageLiveFD(in, executable, dir)
}
func (w *Workspace) stageLiveFD(in *os.File, executable bool, dir string) (c LiveCopy, err error) {
	c.Path = filepath.Join(dir, "copy")
	mode := os.FileMode(0600)
	if executable {
		mode = 0700
	}
	root, err := w.OpenHome(dir)
	if err != nil {
		return c, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	// Keep concurrent forks from inheriting a writable executable descriptor.
	syscall.ForkLock.RLock()
	out, err := root.OpenFile("copy", os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		syscall.ForkLock.RUnlock()
		return c, err
	}
	h := sha256.New()
	_, e := io.Copy(io.MultiWriter(out, h), in)
	err = errors.Join(e, out.Close())
	// Release before RecordPath: instrumentation may itself start a process.
	syscall.ForkLock.RUnlock()
	copy(c.Sum[:], h.Sum(nil))
	w.RecordPath(c.Path)
	return c, err
}
func (c LiveCopy) Changed() (changed bool, err error) {
	in, err := os.OpenFile(c.Path, os.O_RDONLY|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0)
	if err != nil {
		return true, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	info, err := in.Stat()
	if err != nil {
		return true, err
	}
	if !info.Mode().IsRegular() {
		return true, nil
	}
	h := sha256.New()
	if _, err = io.Copy(h, in); err != nil {
		return true, err
	}
	var sum [32]byte
	copy(sum[:], h.Sum(nil))
	return sum != c.Sum, nil
}

// NullInput owns opening the null device for a child.
func NullInput() (*os.File, error) { return os.Open(os.DevNull) }

// PartialLiveFile keeps incomplete recording files inside the swept workspace.
// Publishing a completed recording belongs to U14.
func (w *Workspace) PartialLiveFile() (*os.File, error) {
	return w.temporaryFile()
}
