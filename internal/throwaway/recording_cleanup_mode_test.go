package throwaway

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRecordingCleanupRestoresRunDirectoryMode(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("permission proof requires a non-root user")
	}
	parent := t.TempDir()
	if err := os.Chmod(parent, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	// Restore test-owned access even when a cleanup mutant fails.
	t.Cleanup(func() {
		if err := os.Chmod(w.Path(), 0700); err != nil {
			t.Error(err)
		}
	})
	registry := filepath.Join(w.Path(), "started-sets.json")
	if err := os.WriteFile(registry, []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	child := filepath.Join(w.Path(), "child")
	if err := os.Mkdir(child, 0700); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"one", "two"} {
		if err := os.WriteFile(filepath.Join(child, name), []byte("synthetic"), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Chmod(w.Path(), 0500); err != nil {
		t.Fatal(err)
	}
	// Exercise the descriptor operation directly as well: Darwin's earlier
	// prepareRunCleanup also restores the mode and would hide a no-op here.
	dir, err := os.Open(w.Path())
	if err != nil {
		t.Fatal(err)
	}
	clearErr := clearOwnedCleanupDirectory(dir)
	info, statErr := dir.Stat()
	closeErr := dir.Close()
	if clearErr != nil || statErr != nil || closeErr != nil {
		t.Fatalf("descriptor cleanup: %v %v %v", clearErr, statErr, closeErr)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("descriptor cleanup left mode %v", info.Mode())
	}
	if err := os.Chmod(w.Path(), 0500); err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(w.Path())
	if err != nil || len(entries) != 1 || entries[0].Name() != "started-sets.json" {
		t.Fatalf("cleanup entries=%v error=%v", entries, err)
	}
	data, err := os.ReadFile(registry)
	if err != nil || string(data) != "[]" {
		t.Fatalf("registry=%q error=%v", data, err)
	}
}
