package throwaway

import (
	"os"
	"testing"
)

// QH25: only the earlier inspection must be complete and fully readable to
// prove creation. A later unreadable entry cannot erase a witnessed new path.
func TestCompareCreationRequiresReadableEarlierHome(t *testing.T) {
	for _, row := range []struct {
		name                    string
		beforeFault, afterFault bool
		wantChanges             int
	}{
		{"clean", false, false, 1},
		{"earlier_unreadable", true, false, 0},
		{"later_unreadable", false, true, 1},
	} {
		t.Run(row.name, func(t *testing.T) {
			home := t.TempDir()
			putHome(t, home, "data", "seed")
			putHome(t, home, "locked", "unchanged")
			snapshot := func(fault bool) HomeSnapshot {
				t.Helper()
				h := defaultHomeHooks(openHomeFile)
				h.open = func(r *os.Root, name string) (homeFile, error) {
					if fault && name == "locked" {
						return nil, os.ErrPermission
					}
					return openHomeFile(r, name)
				}
				s, err := snapshotHomeWith(home, h)
				if err != nil || s.Unreadable != fault || s.Incomplete {
					t.Fatalf("snapshot %+v: %v", s, err)
				}
				return s
			}
			before := snapshot(row.beforeFault)
			putHome(t, home, "new", "new data")
			after := snapshot(row.afterFault)
			changes, fault := CompareHomes(before, after)
			if len(changes) != row.wantChanges || fault != (row.beforeFault || row.afterFault) {
				t.Fatalf("changes %+v fault %v", changes, fault)
			}
			assertFix2StoreDecision(t, changes, fault)
			if len(changes) != 0 && (changes[0].Path != "new" || changes[0].Change != "created") {
				t.Fatal(changes)
			}
		})
	}
	// An unfinished later walk still proves creation in its inspected prefix.
	before := HomeSnapshot{}
	after := HomeSnapshot{Incomplete: true, Entries: []HomeEntry{{Path: "new", Kind: "file"}}}
	changes, fault := CompareHomes(before, after)
	if len(changes) != 1 || !fault {
		t.Fatalf("later unfinished: %+v %v", changes, fault)
	}
	assertFix2StoreDecision(t, changes, fault)
	changes, fault = CompareHomes(after, before)
	if len(changes) != 0 || !fault {
		t.Fatalf("earlier unfinished: %+v %v", changes, fault)
	}
}
