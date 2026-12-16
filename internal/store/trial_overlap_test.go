package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteeringPathInsideAliases(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "LiveStore")
	if err := os.Mkdir(live, 0700); err != nil {
		t.Fatal(err)
	}
	alias := filepath.Join(dir, "alias")
	if err := os.Symlink(live, alias); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, root, target string
		want               bool
	}{
		{"root", live, live, true},
		{"missing child through link", live, filepath.Join(alias, "new", "child"), true},
		{"sibling", live, live + "-other", false},
		{"missing root", filepath.Join(live, "new"), filepath.Join(alias, "new", "child"), true},
		{"missing sibling", filepath.Join(live, "new"), filepath.Join(alias, "other"), false},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := SteeringPathInside(row.root, row.target)
			if err != nil || got != row.want {
				t.Fatalf("inside=%v want=%v error=%v", got, row.want, err)
			}
		})
	}
	changed := filepath.Join(dir, "livestore", "new")
	if _, err := os.Stat(filepath.Dir(changed)); err == nil {
		got, err := SteeringPathInside(live, changed)
		if err != nil || !got {
			t.Fatalf("case alias escaped: inside=%v error=%v", got, err)
		}
	} else {
		// A distinct spelling can identify the same directory; inject that identity
		// on case-sensitive volumes while exercising the same ancestor walk.
		other := filepath.Join(dir, "livestore")
		if err := os.Mkdir(other, 0700); err != nil {
			t.Fatal(err)
		}
		got, err := steeringPathInside(live, changed, func(a, b os.FileInfo) bool {
			return os.SameFile(a, b) || strings.EqualFold(a.Name(), b.Name())
		})
		if err != nil || !got {
			t.Fatalf("injected alias escaped: inside=%v error=%v", got, err)
		}
	}
}

func TestSteeringPathInsideFoldedMissingComponent(t *testing.T) {
	dir := t.TempDir()
	live := filepath.Join(dir, "live")
	if err := os.Mkdir(live, 0700); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir, "LIVE")); os.IsNotExist(err) {
		if err := os.Mkdir(filepath.Join(dir, "LIVE"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	got, err := steeringPathInside(filepath.Join(live, "New"), filepath.Join(live, "new", "child"), func(a, b os.FileInfo) bool { return os.SameFile(a, b) || strings.EqualFold(a.Name(), b.Name()) })
	if err != nil || !got {
		t.Fatalf("folded missing component escaped: inside=%v error=%v", got, err)
	}
}
