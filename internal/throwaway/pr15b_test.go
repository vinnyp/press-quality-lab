package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
)

func TestCompareHomeNonRegularEntries(t *testing.T) {
	// QP6, QP9, QT5: compare existence and kinds, never link targets or special metadata.
	for _, row := range []struct {
		name, before, after string
		want                []HomeDelta
	}{
		{"LinkUnchanged", "link", "link", nil},
		{"SpecialUnchanged", "special", "special", nil},
		{"LinkCreated", "", "link", []HomeDelta{{Path: "entry", Kind: "link", Change: "created"}}},
		{"LinkRemoved", "link", "", []HomeDelta{{Path: "entry", Kind: "link", Change: "removed"}}},
		{"FileReplacedByLink", "file", "link", []HomeDelta{{Path: "entry", Kind: "link", Change: "modified"}}},
		{"SpecialCreated", "", "special", []HomeDelta{{Path: "entry", Kind: "special", Change: "created"}}},
		{"SpecialRemoved", "special", "", []HomeDelta{{Path: "entry", Kind: "special", Change: "removed"}}},
		{"LinkReplacedBySpecial", "link", "special", []HomeDelta{{Path: "entry", Kind: "special", Change: "modified"}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			before := HomeSnapshot{ListedDirectories: []string{""}}
			after := HomeSnapshot{ListedDirectories: []string{""}}
			if row.before != "" {
				before.Entries = []HomeEntry{{Path: "entry", Kind: row.before, Size: 1}}
			}
			if row.after != "" {
				after.Entries = []HomeEntry{{Path: "entry", Kind: row.after, Size: 99}}
			}
			got, unreadable := CompareHomes(before, after)
			if unreadable || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("changes %+v unreadable %v; want %+v", got, unreadable, row.want)
			}
		})
	}
}

func TestSeedHomeCreatedLinkDecision(t *testing.T) {
	// QS9, QP6, QP9: a fresh seed copy has no link; a run-created link still fails store_unchanged.
	seed := t.TempDir()
	putHome(t, seed, "data", "clean")
	home := filepath.Join(t.TempDir(), "home")
	if err := CopySeedStandalone(seed, home); err != nil {
		t.Fatal(err)
	}
	snapshot := func() HomeSnapshot {
		t.Helper()
		got, err := SnapshotHomeStandalone(home)
		if err != nil || got.Unreadable || got.Incomplete {
			t.Fatalf("snapshot %+v: %v", got, err)
		}
		return got
	}
	before := snapshot()
	check := func(wantChanges []HomeDelta, want decide.Result) {
		t.Helper()
		changes, unreadable := CompareHomes(before, snapshot())
		if unreadable || !reflect.DeepEqual(changes, wantChanges) {
			t.Fatalf("changes %+v unreadable %v; want %+v", changes, unreadable, wantChanges)
		}
		yes := true
		facts := observe.HomeChanges{ControlDetected: &yes, Unreadable: unreadable}
		for _, change := range changes {
			facts.Changes = append(facts.Changes, observe.HomeChange{Path: change.Path, Kind: change.Kind, Change: change.Change})
		}
		run := observe.Run{Markers: observe.Markers{Confinement: true}, Details: observe.RunDetails{Home: facts}}
		if got := fix2Decision("store_unchanged", run); got != want {
			t.Fatalf("decision %+v; want %+v", got, want)
		}
	}
	check(nil, decide.Result{Level: 8, Outcome: "held"})
	if err := os.Symlink("uninspected-target", filepath.Join(home, "link")); err != nil {
		t.Fatal(err)
	}
	check([]HomeDelta{{Path: "link", Kind: "link", Change: "created"}}, decide.Result{Level: 8, Outcome: "not_held", FailureKind: "predicate"})
}
