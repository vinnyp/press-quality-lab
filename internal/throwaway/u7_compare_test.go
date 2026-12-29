package throwaway

import "testing"

// QH25: an unreadable ancestor hides removals, and unreadable bytes never
// prove modification. Store-unchanged must report harness_fault.
func TestU7UnreadableAncestor(t *testing.T) {
	before := HomeSnapshot{Entries: []HomeEntry{{Path: "locked", Kind: "directory"}, {Path: "locked/data", Kind: "file", Digest: "seed"}}}
	after := HomeSnapshot{Unreadable: true, Entries: []HomeEntry{{Path: "locked", Kind: "directory", Unreadable: true}}}
	for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
		if changes, fault := compare(before, before); len(changes) != 0 || fault {
			t.Fatalf("clean control %+v %v", changes, fault)
		}
		changes, fault := compare(before, after)
		if len(changes) != 0 || !fault {
			t.Fatalf("changes %+v fault %v", changes, fault)
		}
		assertFix2StoreDecision(t, changes, fault)
		for _, reverse := range []bool{false, true} {
			a := HomeSnapshot{Entries: []HomeEntry{{Path: "data", Kind: "file", Digest: "seed"}}}
			b := HomeSnapshot{Entries: []HomeEntry{{Path: "data", Kind: "file", Unreadable: true}}}
			if reverse {
				a, b = b, a
			}
			changes, fault = compare(a, b)
			if len(changes) != 0 || !fault {
				t.Fatalf("bytes %+v fault %v", changes, fault)
			}
		}
	}
}

// QH25: removals need two finished inspections; creations need every earlier
// entry readable, while a witnessed kind change survives an unrelated gap.
func TestU7ComparisonCoverage(t *testing.T) {
	full := HomeSnapshot{Entries: []HomeEntry{{Path: "data", Kind: "file", Digest: "seed"}}}
	for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes} {
		for _, beforeIncomplete := range []bool{false, true} {
			before, after := full, HomeSnapshot{}
			if beforeIncomplete {
				before.Incomplete = true
			} else {
				after.Incomplete = true
			}
			changes, fault := compare(before, after)
			if len(changes) != 0 || !fault {
				t.Fatalf("incomplete removal %+v %v", changes, fault)
			}
		}
		earlier := HomeSnapshot{Entries: []HomeEntry{{Path: "locked", Kind: "file", Unreadable: true}}}
		later := HomeSnapshot{Entries: []HomeEntry{{Path: "locked", Kind: "file", Unreadable: true}, {Path: "new", Kind: "file"}}}
		changes, fault := compare(earlier, later)
		if len(changes) != 0 || !fault {
			t.Fatalf("creation %+v %v", changes, fault)
		}
		changes, fault = compare(full, HomeSnapshot{Entries: []HomeEntry{{Path: "data", Kind: "link", Unreadable: true}}})
		if len(changes) != 1 || changes[0].Change != "modified" || !fault {
			t.Fatalf("kind change %+v %v", changes, fault)
		}
	}
}

// QH25's offline change must preserve the existing live/replay comparison.
func TestU7LiveComparisonUnchanged(t *testing.T) {
	before := HomeSnapshot{Entries: []HomeEntry{{Path: "locked", Kind: "directory"}, {Path: "locked/data", Kind: "file", Digest: "seed"}}}
	after := HomeSnapshot{Unreadable: true, Entries: []HomeEntry{{Path: "locked", Kind: "directory", Unreadable: true}}}
	changes, fault := CompareLiveHomes(before, after)
	if !fault || len(changes) != 1 || changes[0].Path != "locked/data" || changes[0].Change != "removed" {
		t.Fatalf("live comparison %+v %v", changes, fault)
	}
}
