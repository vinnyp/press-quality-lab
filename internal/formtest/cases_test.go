package formtest

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestCaseSplit(t *testing.T) {
	files, err := CaseFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	counts := map[string]int{}
	for _, path := range files {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			ID    string `json:"id"`
			Input struct {
				Mode string `json:"mode"`
			} `json:"input"`
		}
		if err := json.Unmarshal(raw, &c); err != nil {
			t.Fatal(err)
		}
		got[c.ID] = true
		counts[c.Input.Mode]++
	}
	want := map[string]bool{}
	paths, err := filepath.Glob(filepath.Join(kitpath.Resolve(".", kitpath.Offline), "cases/*/case.json"))
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range paths {
		want[filepath.Base(filepath.Dir(path))] = true
	}
	if len(want) != 990 || !reflect.DeepEqual(got, want) {
		t.Fatalf("case union differs from the 990 sealed ids: got %d, want %d", len(got), len(want))
	}
	if !reflect.DeepEqual(counts, map[string]int{"live": 348, "replay": 323, "offline": 319}) {
		t.Fatalf("case modes: %v", counts)
	}
	for _, setting := range []string{kitpath.Current, kitpath.Offline} {
		raw, err := os.ReadFile("../../scripts/" + map[string]string{kitpath.Current: "current-kitpath.txt", kitpath.Offline: "offline-kitpath.txt"}[setting])
		if err != nil {
			t.Fatal(err)
		}
		if string(raw) != setting+"\n" {
			t.Fatal("script setting differs", setting)
		}
	}
}

func TestCaseSplitControls(t *testing.T) {
	for _, fault := range []string{"clean", "overlap", "offline_current", "empty_current", "empty_offline"} {
		t.Run(fault, func(t *testing.T) {
			root := t.TempDir()
			if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module fixture\n"), 0600); err != nil {
				t.Fatal(err)
			}
			write := func(setting, id, mode string) {
				directory := filepath.Join(root, setting, "cases", id)
				if err := os.MkdirAll(directory, 0700); err != nil {
					t.Fatal(err)
				}
				raw := []byte(`{"id":"` + id + `","input":{"mode":"` + mode + `"}}`)
				if err := os.WriteFile(filepath.Join(directory, "case.json"), raw, 0600); err != nil {
					t.Fatal(err)
				}
			}
			write(kitpath.Current, "case-182", "live")
			write(kitpath.Offline, "case-001", "offline")
			if _, err := CaseFiles(root); err != nil {
				t.Fatal("positive control", err)
			}
			want := ""
			switch fault {
			case "overlap":
				write(kitpath.Offline, "case-182", "offline")
				want = "overlapping case id: case-182"
			case "offline_current":
				write(kitpath.Current, "case-182", "offline")
				want = "offline case in current folder: case-182"
			case "empty_current":
				if err := os.RemoveAll(filepath.Join(root, kitpath.Current, "cases")); err != nil {
					t.Fatal(err)
				}
				want = "empty case collection: " + kitpath.Current
			case "empty_offline":
				if err := os.RemoveAll(filepath.Join(root, kitpath.Offline, "cases")); err != nil {
					t.Fatal(err)
				}
				want = "empty case collection: " + kitpath.Offline
			}
			_, err := CaseFiles(root)
			got := ""
			if err != nil {
				got = err.Error()
			}
			if got != want {
				t.Fatalf("got %q want %q", got, want)
			}
		})
	}
}
