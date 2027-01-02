package throwaway

import (
	"os"
	"path/filepath"
	"testing"
)

// QH14 requires mode 0700 even when the process umask permits broader modes.
func TestSeededHomeMode(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(home)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0700 {
		t.Fatalf("QH14 throwaway home mode=%04o", info.Mode().Perm())
	}
}

// QH25 treats a linked home as unreadable and opens nothing behind it.
func TestSeededLinkedHome(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	if before, err := SnapshotHome(home, w); err != nil || before.Unreadable {
		t.Fatalf("control: %+v %v", before, err)
	}
	target := t.TempDir()
	if err := os.WriteFile(filepath.Join(target, "kept"), []byte("synthetic"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(home, home+"_original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, home); err != nil {
		t.Fatal(err)
	}
	got, err := SnapshotHome(home, w)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range got.Entries {
		if entry.Path == "kept" && entry.Kind == "file" && !entry.Unreadable {
			t.Fatalf("QH25 linked home inspected: target file=%s unreadable=%v", entry.Path, got.Unreadable)
		}
	}
	if !got.Unreadable || len(got.Entries) != 0 {
		t.Fatalf("linked home classification: %+v", got)
	}
}

// QE20 leaves the substituted run directory and its bytes untouched.
func TestSeededReplacedRunCleanup(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	// Close retained identities after checking the replacement; cleanup must not
	// be retried through its foreign name.
	defer func() {
		if err := w.closeIdentities(); err != nil {
			t.Error(err)
		}
	}()
	if err := os.Rename(w.Path(), w.Path()+"_original"); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(w.Path(), 0700); err != nil {
		t.Fatal(err)
	}
	kept := filepath.Join(w.Path(), "kept")
	if err := os.WriteFile(kept, []byte("replacement"), 0600); err != nil {
		t.Fatal(err)
	}
	cleanupErr := w.Remove()
	data, readErr := os.ReadFile(kept)
	if os.IsNotExist(readErr) {
		t.Fatal("QE20 replacement directory cleaned: kept file missing")
	}
	if readErr != nil || string(data) != "replacement" {
		t.Fatalf("replacement bytes=%q error=%v", data, readErr)
	}
	if cleanupErr == nil {
		t.Fatal("replacement cleanup incorrectly succeeded")
	}
}
