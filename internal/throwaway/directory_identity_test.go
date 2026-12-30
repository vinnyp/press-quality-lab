package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestCleanupDirectoryReplacement(t *testing.T) {
	for _, nested := range []bool{false, true} {
		for _, phase := range []string{"Control", "AtOpen", "BeforeWalk"} {
			if nested && phase == "BeforeWalk" {
				continue
			}
			swap := phase != "Control"
			name := map[bool]string{false: "Run", true: "Nested"}[nested] + phase
			t.Run(name, func(t *testing.T) {
				base := t.TempDir()
				path := filepath.Join(base, "run")
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
				if nested {
					path = filepath.Join(path, "nested")
					if err := os.Mkdir(path, 0700); err != nil {
						t.Fatal(err)
					}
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
				verify := func() {}
				b := &budget{remaining: MaxWalkEntries, deadline: time.Now().Add(MaxWalkDuration), now: time.Now}
				b.beforeDirectoryOpen = func(_ int, n string) {
					if n != filepath.Base(path) || called {
						return
					}
					called = true
					if !swap {
						return
					}
					if err := os.Rename(path, path+"_original"); err != nil {
						t.Fatal(err)
					}
					if err := os.Mkdir(path, 0751); err != nil {
						t.Fatal(err)
					}
					if err := os.WriteFile(filepath.Join(path, "kept"), []byte("replacement"), 0600); err != nil {
						t.Fatal(err)
					}
					verify = protectReplacement(t, path)
				}
				if phase == "BeforeWalk" {
					swapDirectory := b.beforeDirectoryOpen
					b.beforeDirectoryOpen = nil
					b.device = func(f *os.File) (uint64, error) {
						swapDirectory(0, "run")
						return fileDevice(f)
					}
				}
				err = removeEntry(root, "run", b)
				if !called {
					t.Fatal("open seam not reached")
				}
				if swap {
					if !errors.Is(err, errHomeUnreadable) {
						t.Errorf("replacement not refused: %v", err)
					}
					verify()
					data, e := os.ReadFile(filepath.Join(path, "kept"))
					if e != nil || string(data) != "replacement" {
						t.Fatalf("replacement content %q: %v", data, e)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					if _, err := os.Lstat(filepath.Join(base, "run")); !errors.Is(err, os.ErrNotExist) {
						t.Fatalf("control remains: %v", err)
					}
				}
			})
		}
	}
}
