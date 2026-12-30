package throwaway

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QH25 propagates witnessed ancestor removal through every seeded descendant,
// but a directory that could not be listed supplies no evidence of absence.
func TestClauseNestedRemoval(t *testing.T) {
	for _, replacement := range []string{"missing", "file", "locked"} {
		t.Run(replacement, func(t *testing.T) {
			home := t.TempDir()
			if err := os.MkdirAll(filepath.Join(home, "a", "b"), 0700); err != nil {
				t.Fatal(err)
			}
			putHome(t, home, "a/b/data.json", "seed")
			before, err := snapshotHome(home, openHomeFile)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(filepath.Join(home, "a"), filepath.Join(t.TempDir(), "moved")); err != nil {
				t.Fatal(err)
			}
			hooks := defaultHomeHooks(openHomeFile)
			if replacement == "file" {
				putHome(t, home, "a", "replacement")
			}
			if replacement == "locked" {
				if err := os.Mkdir(filepath.Join(home, "a"), 0700); err != nil {
					t.Fatal(err)
				}
				hooks.openRoot = func(r *os.Root, n string) (*os.Root, error) {
					if n == "a" {
						return nil, os.ErrPermission
					}
					return openHomeRoot(r, n)
				}
			}
			after, err := snapshotHomeWith(home, hooks)
			if err != nil {
				t.Fatal(err)
			}
			for _, compare := range []func(HomeSnapshot, HomeSnapshot) ([]HomeDelta, bool){CompareHomes, CompareRefusalHomes, CompareLiveHomes} {
				changes, unreadable := compare(before, after)
				if replacement == "locked" {
					if len(changes) != 0 || !unreadable {
						t.Fatalf("locked %+v %v", changes, unreadable)
					}
					continue
				}
				got := []string{}
				for _, change := range changes {
					got = append(got, change.Path+":"+change.Change)
				}
				first := "a:removed"
				if replacement == "file" {
					first = "a:modified"
				}
				want := []string{first, "a/b:removed", "a/b/data.json:removed"}
				if unreadable || !reflect.DeepEqual(got, want) {
					t.Fatalf("changes %v unreadable=%v want %v", got, unreadable, want)
				}
			}
		})
	}
}

func TestClauseMissingRunCleanupAndSweep(t *testing.T) {
	base := t.TempDir()
	if err := os.Chmod(base, 0700); err != nil {
		t.Fatal(err)
	}
	w, err := Create(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := w.Publish(Process{PID: 12345, StartTime: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	moved := w.Path() + "-moved"
	if err := os.Rename(w.Path(), moved); err != nil {
		t.Fatal(err)
	}
	if err := w.Remove(); err == nil {
		t.Fatal("missing run cleanup succeeded")
	}
	if _, err := os.Stat(filepath.Join(moved, "process.json")); err != nil {
		t.Fatal("moved directory changed", err)
	}
	if err := os.Mkdir(w.Path(), 0700); err != nil {
		t.Fatal(err)
	}
	putHome(t, w.Path(), "kept", "replacement")
	if err := Sweep(base, func(int) (string, error) { return "", os.ErrNotExist }); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(moved); !os.IsNotExist(err) {
		t.Fatal("moved owner directory was not swept", err)
	}
	if data, err := os.ReadFile(filepath.Join(w.Path(), "kept")); err != nil || string(data) != "replacement" {
		t.Fatalf("unowned replacement changed: %q %v", data, err)
	}
}
