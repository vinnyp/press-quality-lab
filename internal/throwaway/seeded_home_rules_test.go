package throwaway

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
)

// QH14 requires mode 0700 even when the process umask permits broader modes.
func TestSeededHomeMode(t *testing.T) {
	if os.Getenv("PQL_SEEDED_HOME_MODE_CHILD") != "1" {
		executable, err := os.Executable()
		if err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command(executable, "-test.run=^TestSeededHomeMode$", "-test.count=1")
		cmd.Env = append([]string{}, os.Environ()...)
		for i := len(cmd.Env) - 1; i >= 0; i-- {
			if strings.HasPrefix(cmd.Env[i], "PQL_SEEDED_HOME_MODE_CHILD=") {
				cmd.Env = append(cmd.Env[:i], cmd.Env[i+1:]...)
			}
		}
		cmd.Env = append(cmd.Env, "PQL_SEEDED_HOME_MODE_CHILD=1")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("home mode child: %v\n%s", err, out)
		}
		return
	}
	// This process runs only this test; other tests retain their inherited umask.
	syscall.Umask(0)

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
