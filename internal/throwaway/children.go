package throwaway

import (
	"crypto/rand"
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// ErrWorkspaceUnavailable marks a workspace whose pinned identity cannot be opened.
var ErrWorkspaceUnavailable = errors.New("workspace unavailable")

// Child creates a randomly named child through the identity-checked workspace.
func (w *Workspace) Child() (result *Workspace, err error) {
	w.lifetime.Lock()
	defer w.lifetime.Unlock()
	root, err := w.openRoot()
	if err != nil {
		return nil, homeAccessError(err)
	}
	defer func() {
		err = errors.Join(err, root.Close())
		if err != nil && result != nil {
			err = errors.Join(err, result.closeIdentities())
			delete(w.children, result)
			result = nil
		}
	}()
	var name string
	for {
		name = "pql-" + rand.Text()[:10]
		if err := root.Mkdir(name, 0700); errors.Is(err, os.ErrExist) {
			continue
		} else if err != nil {
			return nil, homeAccessError(err)
		}
		break
	}
	child, err := openHomeChild(root, name, syscall.O_RDONLY|syscall.O_DIRECTORY)
	if err != nil {
		return nil, err
	}
	identity, err := child.Stat()
	if err != nil {
		return nil, errors.Join(err, child.Close())
	}
	result = &Workspace{parent: w, path: filepath.Join(w.path, name), identity: identity, device: w.device, identityDirectory: child, lifetime: w.lifetime}
	if w.children == nil {
		w.children = make(map[*Workspace]struct{})
	}
	w.children[result] = struct{}{}
	return result, nil
}

func (w *Workspace) temporaryDirectory() (string, error) {
	child, err := w.Child()
	if err != nil {
		return "", err
	}
	return child.Path(), nil
}

func (w *Workspace) temporaryFile() (_ *os.File, err error) {
	root, err := w.openRoot()
	if err != nil {
		return nil, homeAccessError(err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	name := "pql-file-" + rand.Text()
	f, err := root.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_RDWR, 0600)
	if err != nil {
		return nil, err
	}
	fd, dupErr := syscall.Dup(int(f.Fd()))
	closeErr := f.Close()
	if dupErr != nil {
		return nil, errors.Join(dupErr, closeErr)
	}
	syscall.CloseOnExec(fd)
	result := os.NewFile(uintptr(fd), filepath.Join(w.path, name))
	if closeErr != nil {
		return nil, errors.Join(closeErr, result.Close())
	}
	return result, nil
}
