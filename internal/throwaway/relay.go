package throwaway

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// StageRelay checks and copies the companion beside the resolved engine executable.
func (w *Workspace) StageRelay(engine string) (c LiveCopy, err error) {
	return w.stageRelay(engine, nil)
}
func (w *Workspace) stageRelay(engine string, beforeOpen func()) (c LiveCopy, err error) {
	engine, err = filepath.EvalSymlinks(engine)
	if err != nil {
		return LiveCopy{}, err
	}

	if w == nil {
		return LiveCopy{}, fmt.Errorf("workspace required")
	}
	root, err := os.OpenRoot(filepath.Dir(engine))
	if err != nil {
		return LiveCopy{}, err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	directory, err := root.Open(".")
	if err != nil {
		return LiveCopy{}, err
	}
	defer func() { err = errors.Join(err, directory.Close()) }()
	if err = checkRelayFD(directory, true); err != nil {
		return LiveCopy{}, err
	}
	info, err := root.Lstat("pql-relay")
	if err != nil {
		return LiveCopy{}, err
	}
	if !info.Mode().IsRegular() {
		return LiveCopy{}, fmt.Errorf("relay file type")
	}
	if beforeOpen != nil {
		beforeOpen()
	}
	in, err := openRelayAt(directory)
	if err != nil {
		return LiveCopy{}, err
	}
	defer func() { err = errors.Join(err, in.Close()) }()
	if err = checkRelayFD(in, false); err != nil {
		return LiveCopy{}, err
	}
	dir, err := os.MkdirTemp(w.path, "staging-")
	if err != nil {
		return LiveCopy{}, err
	}
	return w.stageLiveFD(in, true, dir)
}
func checkRelayOwnership(uid, euid uint32) error {
	if uid != 0 && uid != euid {
		return fmt.Errorf("relay ownership")
	}
	return nil
}
func checkRelayFD(file *os.File, directory bool) error {
	info, err := file.Stat()
	if err != nil {
		return err
	}
	if directory && !info.IsDir() || !directory && !info.Mode().IsRegular() {
		return fmt.Errorf("relay file type")
	}
	stat, ok := info.Sys().(*syscall.Stat_t)
	if !ok {
		return fmt.Errorf("relay ownership")
	}
	if err := checkRelayOwnership(stat.Uid, uint32(os.Geteuid())); err != nil {
		return err
	}
	if info.Mode().Perm()&0022 != 0 {
		return fmt.Errorf("relay permissions")
	}
	return relayACL(file)
}
