package observe

import "testing"

// QP20
func TestRefusalSeedWithoutStoreSharedMemory(t *testing.T) {
	seed := HomeSnapshot{Entries: []HomeEntry{{Path: "a.db", Kind: "file"}, {Path: "a.db-shm", Kind: "file", Size: 32}}}
	if got := RefusalSeedFile(seed, "", nil); got != "" {
		t.Fatalf("shared memory gives content: %q", got)
	}
	seed.Entries = append(seed.Entries, HomeEntry{Path: "z.db", Kind: "file", Size: 10})
	if got := RefusalSeedFile(seed, "", nil); got != "z.db" {
		t.Fatalf("control target %q", got)
	}
}
