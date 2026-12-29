package unconfined

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOfflineGuardBothHomes(t *testing.T) {
	for _, changedHome := range []int{0, 1} {
		for _, name := range []string{"store", "store-wal", "store-journal", "config/deep/file"} {
			t.Run(name+string(rune('0'+changedHome)), func(t *testing.T) {
				homes := []string{t.TempDir(), t.TempDir()}
				for _, home := range homes {
					if err := os.MkdirAll(filepath.Join(home, "config/deep"), 0700); err != nil {
						t.Fatal(err)
					}
				}
				g := offlineGuardAt(homes, "store", []string{"config", "missing/leaf"})
				before, err := g.Changes()
				if err != nil || len(before) != 0 {
					t.Fatalf("unchanged: %v %v", before, err)
				}
				if err := os.WriteFile(filepath.Join(homes[changedHome], name), []byte("changed"), 0600); err != nil {
					t.Fatal(err)
				}
				got, err := g.Changes()
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, path := range got {
					if path == name {
						found = true
					}
					if filepath.IsAbs(path) {
						t.Fatalf("absolute path %q", path)
					}
				}
				if !found {
					t.Fatalf("%s not in %v", name, got)
				}
			})
		}
	}
}

func TestOfflineGuardUnreadableBeforeStillConstructed(t *testing.T) {
	home := t.TempDir()
	g := offlineGuardAt([]string{filepath.Join(home, "missing")}, "store", nil)
	if err := os.Mkdir(filepath.Join(home, "missing"), 0700); err != nil {
		t.Fatal(err)
	}
	got, err := g.Changes()
	if err != nil || !reflect.DeepEqual(got, []string{".", "store", "store-journal", "store-wal"}) {
		t.Fatalf("before failure lost: %v %v", got, err)
	}
}

func TestOfflineGuardHomeUnset(t *testing.T) {
	old, exists := os.LookupEnv("HOME")
	if err := os.Unsetenv("HOME"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if exists {
			if err := os.Setenv("HOME", old); err != nil {
				t.Error(err)
			}
		}
	})
	g := NewOfflineGuard("store", nil, t.TempDir())
	got, err := g.Changes()
	if err != nil || !reflect.DeepEqual(got, []string{"."}) {
		t.Fatalf("HOME unset: %v %v", got, err)
	}
}

func TestOfflineGuardUnreadableDirectoryBothSnapshots(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("root can list mode-000 directories")
	}
	home := t.TempDir()
	path := filepath.Join(home, "config")
	if err := os.Mkdir(path, 0000); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chmod(path, 0700); err != nil {
			t.Error(err)
		}
	})
	g := offlineGuardAt([]string{home}, "", []string{"config"})
	got, err := g.Changes()
	if err != nil || !reflect.DeepEqual(got, []string{"config"}) {
		t.Fatalf("unreadable in both snapshots: %v %v", got, err)
	}
}
