package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

// A directory at a removed workspace's path is never pql's own, even when the
// system gives it the old inode number.
func TestRemovedWorkspaceNeverMatchesAgain(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	if w.identity != nil {
		t.Fatal("the identity outlived the directory")
	}
	kept := filepath.Join(w.Path(), "kept")
	if err := os.MkdirAll(kept, 0700); err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); !errors.Is(err, errHomeUnreadable) {
		t.Fatalf("second removal: %v", err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatal("the replacement was changed:", err)
	}
}

// A run directory kept for its started-sets list stays held, so a later
// removal still tells it from a replacement.
func TestKeptWorkspaceStaysHeld(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(w.Path(), "started-sets.json"), []byte("[]"), 0600); err != nil {
		t.Fatal(err)
	}
	child, err := w.Child()
	if err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := w.Remove(); err != nil {
			t.Fatal(err)
		}
		held, err := w.identityDirectory.Stat()
		if err != nil || !os.SameFile(held, w.identity) {
			t.Fatal("the kept directory is no longer held:", err)
		}
		if child.identityDirectory != nil || child.identity != nil {
			t.Fatal("the removed child retained its descriptor or identity")
		}
		if err := child.Remove(); err != nil {
			t.Fatal("missing child removal:", err)
		}

	}
}

func TestParentRemovalClearsDescendantIdentities(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	child, err := w.Child()
	if err != nil {
		t.Fatal(err)
	}
	grandchild, err := child.Child()
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
	for _, descendant := range []*Workspace{child, grandchild} {
		if descendant.identity != nil || descendant.identityDirectory != nil {
			t.Fatal("descendant retained its descriptor or identity")
		}
		if err := descendant.Remove(); err != nil {
			t.Fatal("missing descendant removal:", err)
		}
	}
}
