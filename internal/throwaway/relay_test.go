package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

func TestRelayOwnership(t *testing.T) {
	for _, row := range []struct {
		uid, euid uint32
		allowed   bool
	}{{0, 501, true}, {501, 501, true}, {502, 501, false}} {
		if err := checkRelayOwnership(row.uid, row.euid); (err == nil) != row.allowed {
			t.Fatalf("%+v: %v", row, err)
		}
	}
}

func TestRelaySymlinkAfterLstat(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "pql-relay")
	if err := os.WriteFile(path, []byte("synthetic"), 0700); err != nil {
		t.Fatal(err)
	}
	directory, err := os.Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := directory.Close(); err != nil {
			t.Error(err)
		}
	}()
	file, err := openRelayAt(directory)
	if err != nil {
		t.Fatal(err)
	}
	if err := file.Close(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Lstat(path); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(path, path+".original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("pql-relay.original", path); err != nil {
		t.Fatal(err)
	}
	file, err = openRelayAt(directory)
	if err == nil {
		if closeErr := file.Close(); closeErr != nil {
			t.Error(closeErr)
		}
		t.Fatal("swapped symlink followed")
	}
	if !errors.Is(err, syscall.ELOOP) {
		t.Fatal(err)
	}
}
