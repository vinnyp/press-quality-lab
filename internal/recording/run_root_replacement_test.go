package recording

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestWriterRunRootReplacement(t *testing.T) {
	for _, replace := range []bool{false, true} {
		name := "original"
		if replace {
			name = "link"
		}
		t.Run(name, func(t *testing.T) {
			workspace, err := throwaway.Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			path := filepath.Join(t.TempDir(), "set")
			w, err := CreateStarted(workspace.Path(), lifecycleGrade, path, true, true, Config{Workspace: workspace})
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.Close(); err != nil {
					t.Error(err)
				}
			})
			if err := w.Write("facts.json", []byte("{}\n"), NoTraffic); err != nil {
				t.Fatal(err)
			}
			if err := w.Write("outcomes.json", []byte("{}\n"), NoTraffic); err != nil {
				t.Fatal(err)
			}
			victim := t.TempDir()
			before, err := os.ReadFile(filepath.Join(workspace.Path(), StartedFile))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(victim, StartedFile), before, 0600); err != nil {
				t.Fatal(err)
			}
			if replace {
				if err := os.Rename(workspace.Path(), workspace.Path()+"-original"); err != nil {
					t.Fatal(err)
				}
				if err := os.Symlink(victim, workspace.Path()); err != nil {
					t.Fatal(err)
				}
			}
			_, err = w.Complete()
			if replace {
				if err == nil {
					t.Fatal("completed through replaced run root")
				}
				assertNoComplete(t, path)
			} else if err != nil {
				t.Fatal(err)
			}
			after, err := os.ReadFile(filepath.Join(victim, StartedFile))
			if err != nil || !bytes.Equal(before, after) {
				t.Fatalf("target changed: %q %v", after, err)
			}
			entries, err := os.ReadDir(victim)
			if err != nil || len(entries) != 1 {
				t.Fatalf("target listing %v %v", entries, err)
			}
		})
	}
}
