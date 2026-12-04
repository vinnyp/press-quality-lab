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
	parent, err := os.MkdirTemp(w.path, "live-")
	if err != nil {
		return "", err
	}
	home := filepath.Join(parent, "home")
	if seed == "" {
		err = os.Mkdir(home, 0700)
	} else {
		err = CopySeed(seed, home)
	}
	if err != nil {
		return "", err
	}
	root, err := os.OpenRoot(home)
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	for _, name := range []string{".config", ".local/share", ".cache", ".local/state", ".pql-tmp"} {
		if err := root.MkdirAll(name, 0700); err != nil {
			return "", err
		}
	}
	w.RecordPath(home)
	return home, nil
}

// LiveCopy is a private staging file; Changed never repairs it.
type LiveCopy struct {
	Path string
	Sum  [32]byte
}

// StageLive resolves links within the declared subject directory. If omitted,
// the source parent is the declared directory.
func (w *Workspace) StageLive(source string, executable bool, declared ...string) (c LiveCopy, err error) {
	dir, err := os.MkdirTemp(w.path, "staging-")
	if err != nil {
		return c, err
	}
	directory := filepath.Dir(source)
	if len(declared) > 1 {
		return c, fmt.Errorf("one declared directory required")
	}
	if len(declared) == 1 {
		directory = declared[0]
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
	c.Path = filepath.Join(dir, "copy")
	mode := os.FileMode(0600)
	if executable {
		mode = 0700
	}
	out, err := os.OpenFile(c.Path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return c, err
	}
	h := sha256.New()
	_, e := io.Copy(io.MultiWriter(out, h), in)
	err = errors.Join(e, out.Close())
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
	return os.CreateTemp(w.path, "recording-partial-")
}
