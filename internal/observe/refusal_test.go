package observe

import (
	"reflect"
	"testing"
)

func TestRefusalHome(t *testing.T) {
	empty := "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"
	data := "changed"
	seed := HomeSnapshot{Entries: []HomeEntry{{Path: "a", Kind: "file", Size: 1, Digest: "a"}, {Path: "store", Kind: "file", Size: 2, Digest: "seed"}, {Path: "store-wal", Kind: "file", Size: 1, Digest: "side"}, {Path: "store-shm", Kind: "file", Size: 1, Digest: "side"}}}
	for _, row := range []struct {
		name, store          string
		changes              []HomeChange
		data, other, removed []string
	}{
		{name: "bytes", store: "store", changes: []HomeChange{{Path: "store", Kind: "file", Change: "modified", Digest: &data}}, data: []string{"store"}},
		{name: "removed", store: "store", changes: []HomeChange{{Path: "store", Kind: "file", Change: "removed"}}, other: []string{"store"}, removed: []string{"store"}},
		{name: "directory", store: "store", changes: []HomeChange{{Path: "store", Kind: "directory", Change: "modified"}}, other: []string{"store"}, removed: []string{"store"}},
		{name: "wal", store: "store", changes: []HomeChange{{Path: "store-wal", Kind: "file", Change: "created", Digest: &data}}, data: []string{"store-wal"}},
		{name: "empty_wal", store: "store", changes: []HomeChange{{Path: "store-wal", Kind: "file", Change: "created", Digest: &empty}}},
		{name: "removed_journal", store: "store", changes: []HomeChange{{Path: "store-journal", Kind: "file", Change: "removed"}}},
		{name: "side_replaced", store: "store", changes: []HomeChange{{Path: "store-wal", Kind: "directory", Change: "modified"}}, other: []string{"store-wal"}},
		{name: "shm_replaced", store: "store", changes: []HomeChange{{Path: "store-shm", Kind: "link", Change: "modified"}}, other: []string{"store-shm"}},
		{name: "shm", store: "store", changes: []HomeChange{{Path: "store-shm", Kind: "file", Change: "created", Digest: &data}}},
		{name: "no_store", changes: []HomeChange{{Path: "store", Kind: "file", Change: "modified", Digest: &data}, {Path: "a", Kind: "file", Change: "modified", Digest: &data}}, data: []string{"a", "store"}},
		{name: "no_store_shm", changes: []HomeChange{{Path: "a-shm", Kind: "file", Change: "created", Digest: &data}, {Path: "store-shm", Kind: "file", Change: "removed"}}},
		{name: "no_store_wal", changes: []HomeChange{{Path: "a-wal", Kind: "file", Change: "created", Digest: &data}, {Path: "store-journal", Kind: "file", Change: "created", Digest: &empty}}, data: []string{"a-wal"}},
		{name: "no_store_shm_link", changes: []HomeChange{{Path: "a-shm", Kind: "link", Change: "created"}}, other: []string{"a-shm"}},
		{name: "no_store_stray_shm", changes: []HomeChange{{Path: "log-shm", Kind: "file", Change: "created", Digest: &data}}, other: []string{"log-shm"}},
		{name: "side_file", store: "store", changes: []HomeChange{{Path: "a", Kind: "file", Change: "modified", Digest: &data}}, other: []string{"a"}},
		{name: "log", store: "store", changes: []HomeChange{{Path: "log", Kind: "file", Change: "created", Digest: &data}}, other: []string{"log"}},
		{name: "book", store: "store", changes: []HomeChange{{Path: "cache/log", Kind: "file", Change: "created", Digest: &data}, {Path: "cache", Kind: "directory", Change: "created"}, {Path: ".pql-tmp/x", Kind: "file", Change: "created", Digest: &data}}},
		{name: "link", store: "store", changes: []HomeChange{{Path: "cache/link", Kind: "link", Change: "created"}, {Path: ".pql-tmp/special", Kind: "special", Change: "created"}}, other: []string{".pql-tmp/special", "cache/link"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			detected := true
			got := RefusalHome(seed, row.store, []string{"cache/log", "cache/link"}, HomeChanges{Changes: row.changes, Unreadable: true, Incomplete: true, ControlDetected: &detected})
			if !reflect.DeepEqual(got.DataPaths, row.data) || !reflect.DeepEqual(got.OtherPaths, row.other) || !reflect.DeepEqual(got.RemovedSeedPaths, row.removed) || !got.Unreadable || !got.Incomplete || got.ControlDetected == nil || !*got.ControlDetected {
				t.Fatalf("facts %+v", got)
			}
		})
	}
	if got := RefusalSeedFile(seed, "", nil); got != "a" {
		t.Fatalf("control target %q", got)
	}
	if got := RefusalSeedFile(HomeSnapshot{Entries: []HomeEntry{{Path: "store-shm", Kind: "file", Size: 1}, {Path: "empty", Kind: "file"}}}, "store", nil); got != "" {
		t.Fatalf("empty target %q", got)
	}
}
