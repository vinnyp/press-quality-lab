package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestReadAbsentStore(t *testing.T) {
	// QE17: a read never creates an absent store.
	root := filepath.Join(t.TempDir(), "absent")
	got, err := ReadBaseline(root, "/synthetic/subject.json")
	if err != nil || got != nil {
		t.Fatalf("baseline=%v err=%v", got, err)
	}
	if _, err := os.Lstat(root); !os.IsNotExist(err) {
		t.Fatalf("read created store: %v", err)
	}
}

func TestPreparedBaselineCommit(t *testing.T) {
	// QE17: preparation is invisible, publication is idempotent and preserves existing bytes.
	root := filepath.Join(t.TempDir(), "store")
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	const subject = "/synthetic/subject.json"
	data := []byte(`{"synthetic":"publication"}`)
	prepared, err := st.PrepareBaseline(subject, data)
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(filepath.Dir(prepared.path))
	if err != nil || len(entries) != 0 {
		t.Fatal(entries, err)
	}
	if inUse, err := prepared.Publish(); !inUse || err != nil {
		t.Fatal(inUse, err)
	}
	again, err := st.PrepareBaseline(subject, data)
	if err != nil {
		t.Fatal(err)
	}
	if inUse, err := again.Publish(); !inUse || err != nil {
		t.Fatal(inUse, err)
	}
	published, err := os.ReadFile(prepared.path)
	if err != nil || string(published) != string(data) {
		t.Fatal(string(published), err)
	}
	info, err := os.Stat(prepared.path)
	if err != nil || info.Mode().Perm() != 0600 {
		t.Fatal(info, err)
	}
}
