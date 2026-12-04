package throwaway

import (
	"fmt"
	"os"
	"path/filepath"
	"syscall"
)

// StageRelay checks and copies the companion beside the resolved engine executable.
func (w *Workspace) StageRelay(engine string) (LiveCopy, error) {
	engine, err := filepath.EvalSymlinks(engine)
	if err != nil {
		return LiveCopy{}, err
	}
	dir := filepath.Dir(engine)
	path := filepath.Join(dir, "pql-relay")
	for _, name := range []string{dir, path} {
		info, err := os.Lstat(name)
		if err != nil {
			return LiveCopy{}, err
		}
		if name == dir && !info.IsDir() || name == path && !info.Mode().IsRegular() {
			return LiveCopy{}, fmt.Errorf("relay file type")
		}
		stat, ok := info.Sys().(*syscall.Stat_t)
		if !ok || (stat.Uid != 0 && stat.Uid != uint32(os.Geteuid())) {
			return LiveCopy{}, fmt.Errorf("relay ownership")
		}
		if info.Mode().Perm()&0022 != 0 {
			return LiveCopy{}, fmt.Errorf("relay permissions")
		}
	}
	if w == nil {
		return LiveCopy{}, fmt.Errorf("workspace required")
	}
	return w.StageLive(path, true, dir)
}
