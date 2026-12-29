package throwaway

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

// QH25 requires a completed parent listing, including names with no metadata.
func TestHomeRemovalPositiveProof(t *testing.T) {
	before := HomeSnapshot{ListedDirectories: []string{"", "folder"}, Entries: []HomeEntry{{Path: "folder", Kind: "directory"}, {Path: "folder/data", Kind: "file", Digest: "seed"}}}
	for _, row := range []struct {
		name    string
		after   HomeSnapshot
		removed bool
	}{
		{"no_listing", HomeSnapshot{}, false},
		{"listed_uninspected", HomeSnapshot{ListedDirectories: []string{"", "folder"}, MissingMetadata: []string{"folder/data"}, Unreadable: true}, false},
		{"parent_uninspected", HomeSnapshot{ListedDirectories: []string{""}, MissingMetadata: []string{"folder"}, Unreadable: true}, false},
		{"absent_name", HomeSnapshot{ListedDirectories: []string{"", "folder"}, Entries: []HomeEntry{{Path: "folder", Kind: "directory"}}}, true},
		{"absent_parent", HomeSnapshot{ListedDirectories: []string{""}}, true},
		{"parent_file", HomeSnapshot{ListedDirectories: []string{""}, Entries: []HomeEntry{{Path: "folder", Kind: "file"}}}, true},
		{"parent_file_unreadable", HomeSnapshot{ListedDirectories: []string{""}, Entries: []HomeEntry{{Path: "folder", Kind: "file", Unreadable: true}}}, true},
		{"unfinished", HomeSnapshot{ListedDirectories: []string{""}, Incomplete: true}, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
				changes, unreadable := compare(before, row.after)
				removed := false
				for _, change := range changes {
					if change.Path == "folder/data" && change.Change == "removed" {
						removed = true
					}
				}
				if removed != row.removed {
					t.Fatalf("removed=%t want %t; changes=%+v", removed, row.removed, changes)
				}
				if !row.removed && !unreadable {
					t.Fatal("unknown absence was readable")
				}
			}
		})
	}
}

func TestHomeUnlistableSubfolderMark(t *testing.T) {
	_, after := u7Snapshots(t, false, "readdir")
	for _, entry := range after.Entries {
		if entry.Path == "locked" {
			if !entry.Unreadable {
				t.Fatal("opened but unlistable directory must be marked unreadable")
			}
			return
		}
	}
	t.Fatal("unlistable directory was omitted")
}

func TestHomeAccessClassification(t *testing.T) {
	for _, err := range []error{os.ErrPermission, os.ErrNotExist, syscall.ENOTDIR, syscall.ELOOP, errHomeUnreadable, errOtherDevice} {
		if !errors.Is(homeAccessError(err), ErrWorkspaceUnavailable) {
			t.Fatalf("access failure not classified: %v", err)
		}
	}
	for _, err := range []error{syscall.ENOSPC, syscall.EMFILE, syscall.EIO, errors.Join(os.ErrPermission, syscall.ENOSPC)} {
		if got := homeAccessError(err); got != err {
			t.Fatalf("engine fault changed: %v -> %v", err, got)
		}
	}
}
