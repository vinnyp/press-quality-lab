package throwaway

import (
	"errors"
	"os"
	"path/filepath"
	"testing"
)

func TestFreshHomePreparationErrors(t *testing.T) {
	for _, name := range []string{"write", "empty", "plant", "backdate", "append", "canary", "live_local", "live_config", "live_cache"} {
		t.Run(name, func(t *testing.T) {
			w, err := Create(t.TempDir())
			if err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := w.Remove(); err != nil {
					t.Error(err)
				}
			})
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			switch name {
			case "write":
				if err := os.WriteFile(filepath.Join(home, "blocked"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				err = WriteHomeFiles(home, []NamedFile{{Name: "blocked/file", Data: []byte("value")}}, w)
			case "empty":
				if err := os.Remove(filepath.Join(home, ".pql-tmp")); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, ".pql-tmp"), nil, 0600); err != nil {
					t.Fatal(err)
				}
				err = EmptyHome(home, w)
			case "plant":
				_, err = PlantGivenCanary(home, "missing", "token", "canary", w)
			case "canary":
				_, err = PlantCanary(home, "missing", "token", w)
			case "backdate":
				_, err = BackdatePlanted(home, "missing", w)
			case "append":
				err = AppendStoreControl(home, "missing", w)
			default:
				collision := "." + name[len("live_"):]
				if collision == ".local" {
					if err := os.RemoveAll(filepath.Join(home, collision)); err != nil {
						t.Fatal(err)
					}
				} else if err := os.Remove(filepath.Join(home, collision)); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(filepath.Join(home, collision), nil, 0600); err != nil {
					t.Fatal(err)
				}
				err = PrepareLiveHome(home, w)
			}
			if err == nil || errors.Is(err, ErrWorkspaceUnavailable) {
				t.Fatalf("fresh preparation classified as subject home: %v", err)
			}
		})
	}
}
