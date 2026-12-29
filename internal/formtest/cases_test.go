package formtest

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

// QT7: migration keeps every case id once.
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

// QT7: current offline cases supersede sealed offline cases, never live cases.
func TestCaseSplitControls(t *testing.T) {
	for _, fault := range []string{"clean", "overlap", "overlap_replay", "current_only", "partly_moved", "all_moved", "empty_current", "empty_offline"} {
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
			case "current_only":
				write(kitpath.Current, "case-002", "offline")
			case "overlap_replay":
				write(kitpath.Current, "case-182", "replay")
				write(kitpath.Offline, "case-182", "offline")
				want = "overlapping case id: case-182"
			case "overlap":
				write(kitpath.Offline, "case-182", "offline")
				want = "overlapping case id: case-182"
			case "partly_moved":
				write(kitpath.Current, "case-001", "offline")
				write(kitpath.Offline, "case-002", "offline")
			case "all_moved":
				write(kitpath.Current, "case-001", "offline")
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
			files, err := CaseFiles(root)
			if err == nil {
				wantFiles := []string{filepath.Join(root, kitpath.Current, "cases/case-182/case.json"), filepath.Join(root, kitpath.Offline, "cases/case-001/case.json")}
				if fault == "partly_moved" || fault == "all_moved" {
					wantFiles = []string{filepath.Join(root, kitpath.Current, "cases/case-001/case.json"), filepath.Join(root, kitpath.Current, "cases/case-182/case.json")}
				}
				if fault == "partly_moved" {
					wantFiles = append(wantFiles, filepath.Join(root, kitpath.Offline, "cases/case-002/case.json"))
				}
				if fault == "current_only" {
					wantFiles = append([]string{filepath.Join(root, kitpath.Current, "cases/case-002/case.json")}, wantFiles...)
				}
				if !reflect.DeepEqual(files, wantFiles) {
					t.Fatalf("files = %v, want %v", files, wantFiles)
				}
			}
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
