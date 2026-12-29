package throwaway

import "errors"

// ResolveHome obtains the path from the same identity-checked descriptor used
// for inspection, rather than resolving the subject-controlled home name again.
func (w *Workspace) ResolveHome(home string) (_ string, err error) {
	root, err := w.OpenHome(home)
	if err != nil {
		return "", errors.Join(ErrWorkspaceUnavailable, err)
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	file, err := root.Open(".")
	if err != nil {
		return "", err
	}
	defer func() { err = errors.Join(err, file.Close()) }()
	return homeFilePath(file)
}
