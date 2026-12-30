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

func TestUsedHomeMountedRoot(t *testing.T) {
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	detach := mountUsedHomeImage(t, home)
	file := filepath.Join(home, "kept")
	if err := os.WriteFile(file, []byte("synthetic mount"), 0751); err != nil {
		t.Fatal(err)
	}
	before, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := InspectFile(file)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotHome(home, w)
	if err != nil || !snapshot.Unreadable {
		t.Fatalf("mounted snapshot: %+v %v", snapshot, err)
	}
	scan, err := ScanLiveHome(home, LiveScanOptions{Visit: func(string, []byte, uint32) { t.Error("read mounted home") }}, w)
	if err != nil || !scan.Unreadable {
		t.Fatalf("mounted live/replay scan: %+v %v", scan, err)
	}
	offline, err := ScanHome(home, "", []ScanForm{{"plain", "synthetic mount"}}, nil, nil, false, w)
	if err != nil || !offline.Unreadable || len(offline.Leaks) != 0 {
		t.Fatalf("mounted scan: %+v %v", offline, err)
	}
	if err := w.Remove(); !errors.Is(err, errOtherDevice) {
		t.Fatalf("mounted cleanup: %v", err)
	}
	after, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	got, err := InspectFile(file)
	if err != nil {
		t.Fatal(err)
	}
	if before.Mode() != after.Mode() || facts != got {
		t.Fatalf("mount changed: %v %v %+v %+v", before.Mode(), after.Mode(), facts, got)
	}
	data, err := os.ReadFile(file)
	if err != nil || string(data) != "synthetic mount" {
		t.Fatalf("mount bytes: %q %v", data, err)
	}
	detach()
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
}

func TestSeedMountedSubfolder(t *testing.T) {
	seed := t.TempDir()
	mount := filepath.Join(seed, "mounted")
	if err := os.Mkdir(mount, 0700); err != nil {
		t.Fatal(err)
	}
	detach := mountUsedHomeImage(t, mount)
	defer detach()
	if err := os.WriteFile(filepath.Join(mount, "kept"), []byte("synthetic seed"), 0600); err != nil {
		t.Fatal(err)
	}
	snapshot, err := SnapshotSeed(seed)
	if err != nil || snapshot.Unreadable {
		t.Fatalf("seed snapshot: %+v %v", snapshot, err)
	}
	found := false
	for _, e := range snapshot.Entries {
		if e.Path == "mounted/kept" && e.Digest != "" {
			found = true
		}
	}
	if !found {
		t.Fatal("mounted seed file not hashed")
	}
	w, err := Create(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	home := filepath.Join(w.Path(), "home")
	if err := CopySeed(seed, home, w); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(home, "mounted", "kept"))
	if err != nil || string(data) != "synthetic seed" {
		t.Fatalf("seed copy: %q %v", data, err)
	}
	visited := false
	scan, err := ScanLiveSeed(seed, LiveScanOptions{Visit: func(name string, data []byte, _ uint32) {
		if name == "mounted/kept" && string(data) == "synthetic seed" {
			visited = true
		}
	}})
	if err != nil || scan.Unreadable || !visited {
		t.Fatalf("seed live scan: %+v %v visited %v", scan, err, visited)
	}
	if err := w.Remove(); err != nil {
		t.Fatal(err)
	}
}

func mountUsedHomeImage(t *testing.T, mount string) func() {
	t.Helper()
	image := filepath.Join(t.TempDir(), "synthetic.dmg")
	out, err := exec.Command("hdiutil", "create", "-size", "8m", "-fs", "HFS+", "-volname", "PQLSynthetic", "-ov", image).CombinedOutput()
	if err != nil {
		t.Skipf("cannot create synthetic disk image: %v: %s", err, out)
	}
	out, err = exec.Command("hdiutil", "attach", "-nobrowse", "-mountpoint", mount, image).CombinedOutput()
	if err != nil {
		t.Skipf("cannot attach synthetic disk image: %v: %s", err, out)
	}
	attached := true
	detach := func() {
		if !attached {
			return
		}
		out, err := exec.Command("hdiutil", "detach", mount).CombinedOutput()
		if err != nil {
			out, err = exec.Command("hdiutil", "detach", "-force", mount).CombinedOutput()
		}
		if err != nil {
			t.Fatalf("detach synthetic image: %v: %s", err, out)
		}
		attached = false
	}
	t.Cleanup(detach)
	return detach
}
