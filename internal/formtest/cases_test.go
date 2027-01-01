package formtest

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// QT6 QT7: every current case is read once; sealed cases are no longer inputs.
func TestCaseSplit(t *testing.T) {
	files, err := CaseFiles(".")
	if err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, path := range files {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Input struct {
				Mode string `json:"mode"`
			} `json:"input"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		counts[c.Input.Mode]++
		if !strings.Contains(filepath.ToSlash(path), kitpath.Current+"/cases/") {
			t.Fatal(path)
		}
	}
	// QT7 current cases grow independently of the historical match inventory.
	expected := map[string]int{}
	disk, err := filepath.Glob("../../" + kitpath.Current + "/cases/*/case.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range disk {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		var c struct {
			Input struct {
				Mode string `json:"mode"`
			} `json:"input"`
		}
		if err := json.Unmarshal(data, &c); err != nil {
			t.Fatal(err)
		}
		expected[c.Input.Mode]++
	}
	if !reflect.DeepEqual(counts, expected) {
		t.Fatal(counts)
	}
	raw, err := os.ReadFile("../../scripts/current-kitpath.txt")
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) != kitpath.Current+"\n" {
		t.Fatal("script setting differs")
	}
}

// QT6 QT7: an obsolete collection cannot supply or rescue a current case.
func TestCaseSplitControls(t *testing.T) {
	for _, fault := range []string{"clean", "empty", "mismatch", "duplicate", "invalid"} {
		t.Run(fault, func(t *testing.T) {
			root := t.TempDir()
			write := func(name, data string) {
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			write("go.mod", "module fixture\n")
			write("docs/specs/foreign-kit"+"/cases/foreign/case.json", `{"id":"foreign"}`)
			if fault != "empty" {
				write(kitpath.Current+"/cases/case-001/case.json", `{"id":"case-001"}`)
			}
			switch fault {
			case "mismatch":
				write(kitpath.Current+"/cases/case-001/case.json", `{"id":"wrong"}`)
			case "duplicate":
				write(kitpath.Current+"/cases/case-002/case.json", `{"id":"case-001"}`)
			case "invalid":
				write(kitpath.Current+"/cases/case-001/case.json", `{`)
			}
			files, err := CaseFiles(root)
			if fault == "clean" {
				if err != nil || len(files) != 1 {
					t.Fatalf("%v %v", files, err)
				}
			} else if err == nil {
				t.Fatal("invalid collection accepted", files)
			}
		})
	}
}
