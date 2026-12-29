package throwaway

import (
	"errors"
	"os"
	"syscall"
)

// ResolveHome obtains the path from the same identity-checked descriptor used
// for inspection, rather than resolving the subject-controlled home name again.
func (w *Workspace) ResolveHome(home string) (_ string, err error) {
	root, err := w.OpenHome(home)
	if err != nil {
		return "", homeAccessError(err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	file, err := root.Open(".")
	if err != nil {
		return "", homeAccessError(err)
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	resolved, pathErr := homeFilePath(file)
	return resolved, homeAccessError(pathErr)
}

// homeAccessError classifies subject-controlled access failures at home I/O
// boundaries. Resource and device errors remain engine failures.
func homeAccessError(err error) error {
	if !homeAccessOnly(err) || errors.Is(err, ErrWorkspaceUnavailable) {
		return err
	}
	return errors.Join(ErrWorkspaceUnavailable, err)
}

func homeAccessOnly(err error) bool {
	if err == nil {
		return false
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		for _, cause := range joined.Unwrap() {
			if !homeAccessOnly(cause) {
				return false
			}
		}
		return true
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return homeAccessOnly(wrapped.Unwrap())
	}
	return errors.Is(err, os.ErrPermission) || errors.Is(err, os.ErrNotExist) ||
		errors.Is(err, syscall.ENOTDIR) || errors.Is(err, syscall.ELOOP) ||
		errors.Is(err, errHomeUnreadable) || errors.Is(err, errOtherDevice) ||
		errors.Is(err, ErrWorkspaceUnavailable)
}
