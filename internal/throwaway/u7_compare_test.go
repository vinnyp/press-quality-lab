package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// The failed operation is injected, so root cannot silently defeat the lock.
// Names, kinds and contents still come from real directories and the real walk.
func u7Snapshots(t *testing.T, remove bool, failure string) (HomeSnapshot, HomeSnapshot) {
	t.Helper()
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "locked"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data", "locked/hidden"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("seed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := SnapshotHomeStandalone(home)
	if err != nil {
		t.Fatal(err)
	}
	if remove {
		if err := os.Remove(filepath.Join(home, "data")); err != nil {
			t.Fatal(err)
		}
	}
	h := defaultHomeHooks(openHomeFile)
	switch failure {
	case "chmod":
		original := h.chmod
		h.chmod = func(r *os.Root, n string, m os.FileMode) error {
			if n == "locked" {
				return os.ErrPermission
			}
			return original(r, n, m)
		}
	case "open":
		original := h.openRoot
		h.openRoot = func(r *os.Root, n string) (*os.Root, error) {
			if n == "locked" {
				return nil, os.ErrPermission
			}
			return original(r, n)
		}
	case "list", "readdir":
		var locked *os.Root
		openRoot := h.openRoot
		h.openRoot = func(r *os.Root, n string) (*os.Root, error) {
			child, err := openRoot(r, n)
			if n == "locked" {
				locked = child
			}
			return child, err
		}
		original := h.openDirectory
		h.openDirectory = func(r *os.Root) (*os.File, error) {
			if r == locked {
				if failure == "readdir" {
					return r.Open("hidden")
				}
				return nil, os.ErrPermission
			}
			return original(r)
		}
	case "bound":
		h.entryLimit = 1
	default:
		t.Fatal("unknown failure")
	}
	after, err := snapshotHomeWith(home, h)
	if err != nil {
		t.Fatal(err)
	}
	return before, after
}

// QH25: unreadable ancestors hide only their descendants; unrelated removals
// remain evidence for both offline comparisons.
func TestU7UnreadableAncestor(t *testing.T) {
	for _, failure := range []string{"chmod", "open", "list", "readdir"} {
		for _, remove := range []bool{false, true} {
			t.Run(failure+map[bool]string{false: "Hidden", true: "Removed"}[remove], func(t *testing.T) {
				before, after := u7Snapshots(t, remove, failure)
				if !after.Unreadable || after.Incomplete {
					t.Fatalf("snapshot %+v", after)
				}
				for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
					changes, fault := compare(before, after)
					var want []HomeDelta
					if remove {
						want = []HomeDelta{{Path: "data", Kind: "file", Change: "removed"}}
					}
					if !fault || !reflect.DeepEqual(changes, want) {
						t.Fatalf("changes %+v fault %v", changes, fault)
					}
					if !remove {
						assertFix2StoreDecision(t, changes, fault)
					}
				}
			})
		}
	}
}

func TestU7ComparisonCoverage(t *testing.T) {
	before, after := u7Snapshots(t, true, "bound")
	if !after.Incomplete {
		t.Fatal("bound not recorded")
	}
	for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
		changes, fault := compare(before, after)
		if len(changes) != 0 || !fault {
			t.Fatalf("bound removal %+v %v", changes, fault)
		}
	}
}

// Live/replay historically suppress every removal after a walk failure. These
// are the identical disk-backed snapshots used by the offline regression test.
func TestU7LiveComparisonUnchanged(t *testing.T) {
	before, after := u7Snapshots(t, true, "chmod")
	for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
		changes, fault := compare(before, after)
		if !fault || len(changes) != 1 || changes[0].Path != "data" || changes[0].Change != "removed" {
			t.Fatalf("offline comparison of same snapshots: %+v %v", changes, fault)
		}
	}
	changes, fault := CompareLiveHomes(before, after)
	if !fault || len(changes) != 0 {
		t.Fatalf("live %+v %v", changes, fault)
	}
	// A content read failure was never an unfinished walk in live/replay.
	home := t.TempDir()
	if err := os.WriteFile(filepath.Join(home, "data"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	h := defaultHomeHooks(func(*os.Root, string) (homeFile, error) { return nil, errors.New("read refused") })
	unread, err := snapshotHomeWith(home, h)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, "data")); err != nil {
		t.Fatal(err)
	}
	empty, err := SnapshotHomeStandalone(home)
	if err != nil {
		t.Fatal(err)
	}
	changes, fault = CompareLiveHomes(unread, empty)
	if !fault || len(changes) != 1 || changes[0].Change != "removed" {
		t.Fatalf("live read failure %+v %v", changes, fault)
	}
}
