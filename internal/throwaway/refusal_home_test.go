package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QH25: assertions below cover the rules named in the proof ledger.
func TestRefusalPartialInspection(t *testing.T) {
	home := t.TempDir()
	if err := os.Mkdir(filepath.Join(home, "blocked"), 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"data", "removed", "blocked/hidden"} {
		if err := os.WriteFile(filepath.Join(home, name), []byte("seed"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	before, err := SnapshotHome(home)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "data"), []byte("new"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "log"), []byte("log"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(filepath.Join(home, "removed")); err != nil {
		t.Fatal(err)
	}
	h := defaultHomeHooks(openHomeFile)
	original := h.chmod
	h.chmod = func(root *os.Root, name string, mode os.FileMode) error {
		if filepath.Base(root.Name()) == "blocked" {
			return errors.New("unreadable directory")
		}
		return original(root, name, mode)
	}
	after, err := snapshotHomeWith(home, h)
	if err != nil {
		t.Fatal(err)
	}
	changes, unreadable := CompareRefusalHomes(before, after)
	var names []string
	for _, change := range changes {
		names = append(names, change.Path)
	}
	if !unreadable || !after.Incomplete || !reflect.DeepEqual(names, []string{"data", "log", "removed"}) {
		t.Fatalf("changes %+v unreadable %v snapshot %+v", changes, unreadable, after)
	}
	old, _ := CompareHomes(before, after)
	if len(old) != 1 || old[0].Path != "data" {
		t.Fatalf("store comparator changed: %+v", old)
	}
}

func TestIsDirectoryRefusesLinks(t *testing.T) {
	base := t.TempDir()
	home, file, link := filepath.Join(base, "home"), filepath.Join(base, "file"), filepath.Join(base, "link")
	if err := os.Mkdir(home, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, nil, 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(home, link); err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]bool{home: true, file: false, link: false} {
		if got, err := IsDirectory(path); err != nil || got != want {
			t.Fatalf("%s: got %v %v want %v", filepath.Base(path), got, err, want)
		}
	}
	if _, err := IsDirectory(filepath.Join(base, "missing")); err == nil {
		t.Fatal("missing home accepted")
	}
}
