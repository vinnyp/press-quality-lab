package throwaway

import (
	"path/filepath"
)

// StageLiveSeed copies a pristine seed once, then inventories the private bytes.
// It adds no generated home directories to the approval's content inventory.
func (w *Workspace) StageLiveSeed(source string) (string, HomeSnapshot, error) {
	dir, err := w.temporaryDirectory()
	if err != nil {
		return "", HomeSnapshot{}, err
	}
	copied := filepath.Join(dir, "seed")
	if err := CopySeed(source, copied, w); err != nil {
		return "", HomeSnapshot{}, err
	}
	w.RecordPath(copied)
	snapshot, err := SnapshotHome(copied, w)
	return copied, snapshot, err
}
