package throwaway

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"syscall"
)

// ClaudeBundleEntryError identifies an entry that cannot be copied safely.
type ClaudeBundleEntryError struct{ Entry, Reason string }

func (e *ClaudeBundleEntryError) Error() string {
	return fmt.Sprintf("claude bundle entry %q: %s", e.Entry, e.Reason)
}

// ErrClaudeExecutableMissing reports that the planned executable no longer
// exists. Any other copy failure is a different error.
var ErrClaudeExecutableMissing = errors.New("claude executable no longer exists")

// ClaudeBundle returns the enclosing app root, or empty for a standalone file.
func ClaudeBundle(executable string) (string, error) {
	macos := filepath.Dir(executable)
	contents := filepath.Dir(macos)
	bundle := filepath.Dir(contents)
	if filepath.Base(macos) != "MacOS" || filepath.Base(contents) != "Contents" || !strings.HasSuffix(filepath.Base(bundle), ".app") {
		return "", nil
	}
	_, err := os.Stat(filepath.Join(contents, "Info.plist"))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	return bundle, nil
}

// StageClaude copies the executable or its enclosing app into private staging.
func (w *Workspace) StageClaude(executable string) (LiveCopy, string, error) {
	return w.stageClaude(executable, nil)
}

func (w *Workspace) stageClaude(executable string, beforeOpen func(string)) (LiveCopy, string, error) {
	return w.stageClaudeWithDirectoryOpen(executable, beforeOpen, nil)
}

func (w *Workspace) stageClaudeWithDirectoryOpen(executable string, beforeOpen, beforeDirectoryOpen func(string)) (c LiveCopy, copiedBundle string, err error) {
	bundle, err := ClaudeBundle(executable)
	if err != nil {
		return c, "", err
	}
	if _, statErr := os.Lstat(executable); errors.Is(statErr, os.ErrNotExist) {
		return c, "", fmt.Errorf("%w: %w", ErrClaudeExecutableMissing, statErr)
	}
	defer func() { err = classifyClaudeCopyError(executable, err) }()
	directory, err := w.temporaryDirectory()
	if err != nil {
		return c, "", err
	}
	w.RecordPath(directory)
	source, relative := filepath.Dir(executable), filepath.Base(executable)
	if bundle != "" {
		source = bundle
		relative, err = filepath.Rel(bundle, executable)
		if err != nil {
			return c, "", err
		}
		copiedBundle = filepath.Join(directory, filepath.Base(bundle))
		directory = copiedBundle
	}
	root, err := os.OpenRoot(source)
	if err != nil {
		return c, copiedBundle, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	if bundle != "" {
		err = copyClaudeEntry(root, root, ".", directory, ".", beforeOpen, beforeDirectoryOpen)
	} else {
		err = copyClaudeEntry(root, root, relative, filepath.Join(directory, relative), relative, beforeOpen, beforeDirectoryOpen)
	}
	if err != nil {
		return c, copiedBundle, err
	}
	if bundle != "" {
		if err := checkClaudeBundleLinks(directory); err != nil {
			return c, copiedBundle, err
		}
	}
	c.Path = filepath.Join(directory, relative)
	w.RecordPath(c.Path)
	c.Sum, err = DigestClaude(c.Path)
	return c, copiedBundle, err
}

// classifyClaudeCopyError applies E-23 after a failed copy: an executable
// removed while the copy ran is the same refusal as one removed before it, not
// an engine fault.
func classifyClaudeCopyError(executable string, err error) error {
	if err == nil || errors.Is(err, ErrClaudeExecutableMissing) {
		return err
	}
	if _, statErr := os.Lstat(executable); errors.Is(statErr, os.ErrNotExist) {
		return fmt.Errorf("%w: %w", ErrClaudeExecutableMissing, errors.Join(statErr, err))
	}
	return err
}

func copyClaudeEntry(bundleRoot, parent *os.Root, name, destination, relative string, beforeOpen, beforeDirectoryOpen func(string)) (err error) {
	reject := func(reason string) error { return &ClaudeBundleEntryError{relative, reason} }
	info, err := parent.Lstat(name)
	if err != nil {
		return reject(err.Error())
	}
	if info.Mode()&os.ModeSymlink != 0 {
		target, err := parent.Readlink(name)
		if err != nil {
			return reject(err.Error())
		}
		if err := checkClaudeLink(bundleRoot, relative, target); err != nil {
			return err
		}
		return os.Symlink(target, destination)
	}
	if !info.IsDir() && !info.Mode().IsRegular() {
		return reject("unsupported file type")
	}
	if beforeOpen != nil {
		beforeOpen(relative)
	}
	var in *os.File
	if name == "." {
		in, err = parent.Open(".")
	} else {
		flags := syscall.O_RDONLY
		if info.IsDir() {
			flags |= syscall.O_DIRECTORY
		}
		in, err = OpenChild(parent, name, flags)
	}
	if err != nil {
		return reject(err.Error())
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	actual, err := in.Stat()
	if err != nil {
		return reject(err.Error())
	}
	if !os.SameFile(info, actual) {
		return reject("entry changed before open")
	}
	if info.IsDir() {
		if err := os.Mkdir(destination, 0700); err != nil {
			return err
		}
		// Check that the rooted directory is the same directory we opened.
		if beforeDirectoryOpen != nil {
			beforeDirectoryOpen(relative)
		}
		child, err := parent.OpenRoot(name)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, child.Close()) }()
		pinned, err := child.Stat(".")
		if err != nil || !os.SameFile(actual, pinned) {
			return reject("directory changed before open")
		}
		entries, err := in.ReadDir(-1)
		if err != nil {
			return err
		}
		slices.SortFunc(entries, func(a, b os.DirEntry) int { return strings.Compare(a.Name(), b.Name()) })
		for _, entry := range entries {
			if err := copyClaudeEntry(bundleRoot, child, entry.Name(), filepath.Join(destination, entry.Name()), filepath.Join(relative, entry.Name()), beforeOpen, beforeDirectoryOpen); err != nil {
				return err
			}
		}
		return os.Chmod(destination, info.Mode().Perm())
	}
	if !actual.Mode().IsRegular() {
		return reject("opened file is not regular")
	}
	// Keep concurrent forks from inheriting a writable executable descriptor.
	syscall.ForkLock.RLock()
	defer syscall.ForkLock.RUnlock()
	out, err := os.OpenFile(destination, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	return errors.Join(copyErr, out.Chmod(info.Mode().Perm()), out.Close())
}

func checkClaudeLink(root *os.Root, relative, target string) error {
	reject := func(reason string) error { return &ClaudeBundleEntryError{relative, reason} }
	if filepath.IsAbs(target) {
		return reject("absolute link leaves bundle")
	}
	linkPath := filepath.Dir(relative) + string(filepath.Separator) + target
	if _, err := root.Stat(linkPath); err != nil && !errors.Is(err, os.ErrNotExist) {
		return reject("escaping or unreadable link: " + err.Error())
	}
	return nil
}

func checkClaudeBundleLinks(directory string) (err error) {
	root, err := os.OpenRoot(directory)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	return fs.WalkDir(root.FS(), ".", func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.Type()&os.ModeSymlink == 0 {
			return nil
		}
		relative := filepath.FromSlash(path)
		target, err := root.Readlink(relative)
		if err != nil {
			return &ClaudeBundleEntryError{relative, err.Error()}
		}
		return checkClaudeLink(root, relative, target)
	})
}
