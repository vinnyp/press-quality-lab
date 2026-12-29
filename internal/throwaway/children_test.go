package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestWorkspaceReplacementCreatesNothing(t *testing.T) {
	for _, ancestor := range []bool{false, true} {
		t.Run(map[bool]string{false: "workspace", true: "ancestor"}[ancestor], func(t *testing.T) {
			outer, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			w := outer
			if ancestor {
				w, err = outer.Child()
				if err != nil {
					t.Fatal(err)
				}
			}
			victim := t.TempDir()
			if err := os.WriteFile(filepath.Join(victim, "kept"), []byte("synthetic victim"), 0751); err != nil {
				t.Fatal(err)
			}
			before, err := os.Stat(filepath.Join(victim, "kept"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Rename(outer.Path(), outer.Path()+"-original"); err != nil {
				t.Fatal(err)
			}
			if err := os.Symlink(victim, outer.Path()); err != nil {
				t.Fatal(err)
			}
			for name, create := range map[string]func() error{
				"child": func() error { _, e := w.Child(); return e },
				"live":  func() error { _, e := w.LiveHome(""); return e },
				"seed":  func() error { _, _, e := w.StageLiveSeed(victim); return e },
				"partial": func() error {
					f, e := w.PartialLiveFile()
					if f != nil {
						e = errors.Join(e, f.Close())
					}
					return e
				},
				"calibration": func() error { _, e := w.CalibrateRead(); return e },
				"trial":       func() error { _, e := w.ClaudeTrial("trial", nil); return e },
			} {
				if err := create(); !errors.Is(err, ErrWorkspaceUnavailable) {
					t.Errorf("%s: %v", name, err)
				}
			}
			entries, err := os.ReadDir(victim)
			if err != nil {
				t.Fatal(err)
			}
			names := []string{}
			for _, e := range entries {
				names = append(names, e.Name())
			}
			if !reflect.DeepEqual(names, []string{"kept"}) {
				t.Fatalf("victim listing: %v", names)
			}
			after, err := os.Stat(filepath.Join(victim, "kept"))
			if err != nil {
				t.Fatal(err)
			}
			if before.Mode() != after.Mode() || before.Size() != after.Size() || before.ModTime() != after.ModTime() {
				t.Fatal("victim metadata changed")
			}
			data, err := os.ReadFile(filepath.Join(victim, "kept"))
			if err != nil || string(data) != "synthetic victim" {
				t.Fatalf("victim bytes: %q %v", data, err)
			}
		})
	}
}
