package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QH25: reset a locked child before opening it, in comparisons and leak scans.
func TestOfflineModeReset(t *testing.T) {
	for _, mode := range []string{"snapshot", "scan"} {
		t.Run(mode, func(t *testing.T) {
			home := t.TempDir()
			locked := filepath.Join(home, "locked")
			t.Cleanup(func() {
				if err := os.Chmod(locked, 0700); err != nil {
					t.Error(err)
				}
			})
			if err := os.Mkdir(locked, 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(locked, "data"), []byte("value"), 0000); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(locked, 0000); err != nil {
				t.Fatal(err)
			}
			if mode == "scan" {
				got, err := ScanHomeStandalone(home, "", []ScanForm{{Name: "plain", Text: "value"}}, nil, nil, false)
				if err != nil || got.Unreadable || !reflect.DeepEqual(got.Leaks, []ScanLeak{{Place: "home/locked/data", Encoding: "plain"}}) {
					t.Fatalf("scan %+v: %v", got, err)
				}
			} else {
				got, err := SnapshotHomeStandalone(home)
				if err != nil || got.Unreadable || len(got.Entries) != 2 || got.Entries[1].Path != "locked/data" || got.Entries[1].Digest != "cd42404d52ad55ccfa9aca4adc828aa5800ad9d385a0671fbcbf724118320619" {
					t.Fatalf("snapshot %+v: %v", got, err)
				}
			}
		})
	}
}

// QH25: swaps before mode reset, before open, and after descriptor pinning
// neither visit a link target nor change its mode, even for an in-root link.
func TestOfflineDirectorySwap(t *testing.T) {
	for _, point := range []string{"before_mode", "during_mode", "before_open", "after_open"} {
		t.Run(point, func(t *testing.T) {
			home := t.TempDir()
			for _, name := range []string{"child", "target"} {
				if err := os.Mkdir(filepath.Join(home, name), 0700); err != nil {
					t.Fatal(err)
				}
			}
			if err := os.WriteFile(filepath.Join(home, "target", "sentinel"), []byte("value"), 0400); err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(filepath.Join(home, "target"), 0500); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(filepath.Join(home, "target"), 0700); err != nil {
					t.Error(err)
				}
			})
			swapped := false
			swap := func() {
				if swapped {
					return
				}
				swapped = true
				if err := os.Rename(filepath.Join(home, "child"), filepath.Join(home, "old")); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink("target", filepath.Join(home, "child")); err != nil {
					t.Fatal(err)
				}
			}
			h := defaultHomeHooks(openHomeFile)
			chmod := h.chmod
			h.chmod = func(r *os.Root, n string, m os.FileMode) error {
				if n == "target" {
					return os.ErrPermission
				}
				if n == "child" && point == "before_mode" {
					swap()
				}
				if n == "child" && point == "during_mode" {
					return chmodHomeEntryWith(r, n, m, swap)
				}
				return chmod(r, n, m)
			}
			h.openRoot = func(r *os.Root, n string) (*os.Root, error) {
				if n != "child" {
					return nil, os.ErrPermission
				} // Never inspect the control target itself.
				if point == "before_open" {
					swap()
				}
				if point == "after_open" {
					return openHomeRootWith(r, n, swap)
				}
				return openHomeRoot(r, n)
			}
			got, err := snapshotHomeWith(home, h)
			if err != nil || !swapped {
				t.Fatalf("swap=%v: %v", swapped, err)
			}
			for _, e := range got.Entries {
				if e.Path == "child/sentinel" {
					t.Fatal("followed replacement link")
				}
			}
			info, err := os.Stat(filepath.Join(home, "target"))
			if err != nil || info.Mode().Perm() != 0500 {
				t.Fatalf("target mode %v: %v", info, err)
			}
		})
	}
}

// QH34: metadata inspection of a real home never repairs permissions.
func TestOfflineMetadataPreservesModes(t *testing.T) {
	home := t.TempDir()
	dir := filepath.Join(home, "config")
	if err := os.Mkdir(dir, 0500); err != nil {
		t.Fatal(err)
	}
	if _, err := OfflineHomeMetadata(home, "", []string{"config"}); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0500 {
		t.Fatalf("mode changed: %v %v", info, err)
	}
	if err := os.Chmod(dir, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(dir, 0700); err != nil {
			t.Error(err)
		}
	})
	got, err := OfflineHomeMetadata(home, "", []string{"config"})
	if err != nil {
		t.Fatal(err)
	}
	info, err = os.Stat(dir)
	if err != nil || info.Mode().Perm() != 0000 {
		t.Fatalf("locked mode changed: %v %v", info, err)
	}
	if !got["config"].Unreadable {
		t.Fatalf("locked directory not unreadable: %+v", got)
	}
}
