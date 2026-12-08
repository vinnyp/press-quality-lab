package throwaway

import (
	"os"
	"path/filepath"
)

// StageLiveSeed copies a pristine seed once, then inventories the private bytes.
// It adds no generated home directories to the approval's content inventory.
func (w *Workspace) StageLiveSeed(source string) (string, HomeSnapshot, error) {
	dir, err := os.MkdirTemp(w.path, "approved-seed-")
	if err != nil {
		return "", HomeSnapshot{}, err
	}
	copied := filepath.Join(dir, "seed")
	if err := CopySeed(source, copied); err != nil {
		return "", HomeSnapshot{}, err
	}
	w.RecordPath(copied)
	snapshot, err := SnapshotHome(copied)
	return copied, snapshot, err
}
