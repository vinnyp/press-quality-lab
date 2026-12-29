package observe

import "testing"

// QH27 requires unchanged bytes, independently of metadata and file identity.
func TestPlantedBytesUnchanged(t *testing.T) {
	digest := "original"
	changed := "different"
	for _, row := range []struct {
		name string
		home HomeChanges
		want bool
	}{
		{name: "unchanged", want: true},
		{name: "metadata", home: HomeChanges{Changes: []HomeChange{{Path: "secret", Kind: "file", Change: "modified", Digest: &digest}}}, want: true},
		{name: "bytes", home: HomeChanges{Changes: []HomeChange{{Path: "secret", Kind: "file", Change: "modified", Digest: &changed}}}},
		{name: "missing_digest", home: HomeChanges{Changes: []HomeChange{{Path: "secret", Kind: "file", Change: "modified"}}}},
		{name: "removed", home: HomeChanges{Changes: []HomeChange{{Path: "secret", Kind: "file", Change: "removed", Digest: &digest}}}},
		{name: "link", home: HomeChanges{Changes: []HomeChange{{Path: "secret", Kind: "link", Change: "modified", Digest: &digest}}}},
		{name: "unrelated", home: HomeChanges{Changes: []HomeChange{{Path: "other", Kind: "file", Change: "modified", Digest: &changed}}}, want: true},
		{name: "unreadable", home: HomeChanges{Unreadable: true}},
		{name: "incomplete", home: HomeChanges{Incomplete: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			before := HomeSnapshot{Entries: []HomeEntry{{Path: "secret", Kind: "file", Digest: digest}}}
			if got := PlantedBytesUnchanged(before, row.home, "secret"); got != row.want {
				t.Fatalf("got %t want %t", got, row.want)
			}
		})
	}
	if PlantedBytesUnchanged(HomeSnapshot{}, HomeChanges{}, "secret") {
		t.Fatal("absent before digest proved bytes")
	}
}
