package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

// QE20: neither a lookup/open race nor a rename of a pinned directory may
// relax a replacement's mode, delete its content, or remove the replacement.
func TestCleanupModeReplacement(t *testing.T) {
	for _, route := range []string{"walk", "expected_walk", "entry", "prepare"} {
		for _, point := range []string{"before_pin", "after_pin"} {
			if route == "prepare" && point == "after_pin" {
				continue
			}
			t.Run(route+"/"+point, func(t *testing.T) {
				base := t.TempDir()
				path := filepath.Join(base, "run")
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				expected, err := os.Lstat(path)
				if err != nil {
					t.Fatal(err)
				}
				root, err := os.OpenRoot(base)
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					if err := root.Close(); err != nil {
						t.Error(err)
					}
				}()
				called := false
				var replacement os.FileInfo
				swap := func(_ int, name string) {
					if name != "run" || called {
						return
					}
					called = true
					if err := os.Rename(path, path+"_original"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(path, "kept"), []byte("replacement"), 0600); err != nil {
						t.Fatal(err)
					}
					if err := os.Chmod(path, 0751); err != nil {
						t.Fatal(err)
					}
					replacement, err = os.Lstat(path)
					if err != nil {
						t.Fatal(err)
					}
				}
				b := &budget{remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now}
				if point == "before_pin" {
					b.beforeCleanupOpen = swap
				} else {
					b.beforeCleanupChange = swap
				}
				switch route {
				case "walk":
					err = removeWalkEntry(root, "run", b)
				case "expected_walk":
					err = removeWalkEntry(root, "run", b, expected)
				case "entry":
					err = removeEntry(root, "run", b, expected)
				case "prepare":
					err = prepareRunCleanup(root, "run", expected, b)
				}
				if !called {
					t.Fatal("mode-change seam was not reached")
				}
				if !errors.Is(err, errHomeUnreadable) {
					t.Errorf("replacement not refused: %v", err)
				}
				actual, statErr := os.Lstat(path)
				if statErr != nil {
					t.Fatal("replacement missing:", statErr)
				}
				if !os.SameFile(replacement, actual) || actual.Mode().Perm() != 0751 {
					t.Errorf("replacement identity or mode changed: %v", actual)
				}
				data, readErr := os.ReadFile(filepath.Join(path, "kept"))
				if readErr != nil || string(data) != "replacement" {
					t.Errorf("replacement content %q: %v", data, readErr)
				}
			})
		}
	}
}
