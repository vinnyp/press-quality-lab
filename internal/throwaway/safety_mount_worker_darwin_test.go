package throwaway

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestSafetyMountedImageCleanup(t *testing.T) {
	// QE20: cleanup must leave a real mounted volume's file intact.
	parent := t.TempDir()
	image := filepath.Join(parent, "synthetic.dmg")
	out, err := exec.Command("hdiutil", "create", "-size", "8m", "-fs", "HFS+", "-volname", "PQLSynthetic", "-ov", image).CombinedOutput()
	if err != nil {
		t.Fatalf("create synthetic image: %v: %s", err, out)
	}
	w, err := Create(parent)
	if err != nil {
		t.Fatal(err)
	}
	mount := filepath.Join(w.Path(), "mounted")
	if err := os.Mkdir(mount, 0700); err != nil {
		t.Fatal(err)
	}
	attached := false
	detach := func() {
		if !attached {
			return
		}
		out, err := exec.Command("hdiutil", "detach", mount).CombinedOutput()
		if err != nil {
			out, err = exec.Command("hdiutil", "detach", "-force", mount).CombinedOutput()
		}
		if err != nil {
			t.Errorf("detach synthetic image: %v: %s", err, out)
			return
		}
		attached = false
	}
	t.Cleanup(detach)
	attach := func() {
		out, err := exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput()
		if err != nil {
			t.Skipf("hdiutil cannot attach a synthetic image: %v: %s", err, out)
		}
		attached = true
	}
	attach()
	sentinel := filepath.Join(mount, "kept")
	if err := os.WriteFile(sentinel, []byte("synthetic kept bytes"), 0400); err != nil {
		t.Fatal(err)
	}
	sibling := filepath.Join(w.Path(), "sibling")
	if err := os.WriteFile(sibling, []byte("remove"), 0600); err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); !errors.Is(err, errOtherDevice) {
		t.Fatalf("mounted cleanup: %v", err)
	}
	if _, err := os.Stat(sibling); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("ordinary sibling remains: %v", err)
	}
	detach()
	if attached {
		t.Fatal("first detach failed")
	}
	attach()
	data, err := os.ReadFile(sentinel)
	if err != nil || string(data) != "synthetic kept bytes" {
		t.Fatalf("mounted contents %q: %v", data, err)
	}
	detach()
}
