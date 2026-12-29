package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"syscall"
)

// Pin the child with a no-follow open before creating a Root from its trusted
// descriptor path. Resolving the subject's name a second time would race links.
func openHomeRoot(parent *os.Root, name string) (root *os.Root, err error) {
	return openHomeRootWith(parent, name, nil)
}

func openHomeRootWith(parent *os.Root, name string, pinned func()) (root *os.Root, err error) {
	f, err := openHomeChild(parent, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, f.Close()) }()
	if pinned != nil {
		pinned()
	}
	return os.OpenRoot(homeDescriptorPath(f.Fd()))
}

// openRoot reopens the workspace through its parent, refuses links and mounts,
// and compares the descriptor with the identity captured by Create.
func (w *Workspace) openRoot() (root *os.Root, err error) {
	parent, err := os.OpenRoot(filepath.Dir(w.path))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	root, err = openHomeRoot(parent, filepath.Base(w.path))
	if err != nil {
		return nil, err
	}
	actual, e := root.Stat(".")
	if e != nil || w.identity == nil || !os.SameFile(w.identity, actual) {
		return nil, errors.Join(errHomeUnreadable, e, root.Close())
	}
	return root, nil
}

// OpenHome walks from the pinned workspace one component at a time. No
// subject-controlled ancestor is resolved by a pathname open.
func (w *Workspace) OpenHome(home string) (root *os.Root, err error) {
	relative, err := filepath.Rel(w.path, home)
	if err != nil || !filepath.IsLocal(relative) {
		return nil, errHomeUnreadable
	}
	root, err = w.openRoot()
	if err != nil {
		return nil, err
	}
	if relative == "." {
		return root, nil
	}
	for _, part := range strings.Split(relative, string(filepath.Separator)) {
		next, e := openHomeRoot(root, part)
		e = errors.Join(e, root.Close())
		if e != nil {
			if next != nil {
				e = errors.Join(e, next.Close())
			}
			return nil, e
		}
		root = next
	}
	return root, nil
}

// Standalone callers have no workspace provenance to validate. Production
// inspection supplies its workspace; the standalone form still refuses a
// final link or mount (and is useful for owner-created fixture homes).
func openTemporaryHome(home string, workspaces ...*Workspace) (root *os.Root, err error) {
	if len(workspaces) > 0 && workspaces[0] != nil {
		return workspaces[0].OpenHome(home)
	}
	parent, err := os.OpenRoot(filepath.Dir(home))
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	return openHomeRoot(parent, filepath.Base(home))
}

// makeHomeRoot creates only an immediate child of an already checked parent.
// It also handles a reused home without following a replacement link.
func makeHomeRoot(home string, workspace ...*Workspace) (*os.Root, error) {
	return createHomeRoot(home, true, workspace...)
}
func createHomeRoot(home string, reuse bool, workspace ...*Workspace) (root *os.Root, err error) {
	parent, err := openTemporaryHome(filepath.Dir(home), workspace...)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, parent.Close()) }()
	name := filepath.Base(home)
	if err := parent.Mkdir(name, 0700); err != nil && (!reuse || !errors.Is(err, os.ErrExist)) {
		return nil, err
	}
	return openHomeRoot(parent, name)
}
