package main

import (
	"bytes"
	"encoding/json"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"
)

// QT5: the oracle must not acquire the engine's offline source, even through
// another package. These three existing utilities do not collect observations.
func TestRecorderIndependent(t *testing.T) {
	const prefix = "github.com/vinnyp/press-quality-lab/internal/"
	visited := map[string]bool{}
	var inspect func(string)
	inspect = func(dir string) {
		if visited[dir] {
			return
		}
		visited[dir] = true
		entries, err := os.ReadDir(dir)
		if err != nil {
			t.Fatal(err)
		}
		for _, entry := range entries {
			if !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") && dir != "." {
				continue
			}
			f, err := parser.ParseFile(token.NewFileSet(), filepath.Join(dir, entry.Name()), nil, parser.ImportsOnly)
			if err != nil {
				t.Fatal(err)
			}
			for _, imp := range f.Imports {
				path, err := strconv.Unquote(imp.Path.Value)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.HasPrefix(path, prefix) {
					continue
				}
				name := strings.TrimPrefix(path, prefix)
				if name != "jcs" && name != "strictjson" && name != "kitpath" {
					t.Errorf("recorder imports engine package %s", path)
					continue
				}
				inspect(filepath.Join("../..", "internal", name))
			}
		}
	}
	// Parse every source file regardless of tags, and follow utility imports.
	inspect(".")
}

// QT6/QT7: the population comes from current case directories. A newly added
// case runs without a list edit; exceptions need a reason and an existing case.
func TestPlanPopulation(t *testing.T) {
	for _, tc := range []struct {
		name       string
		exceptions map[string]string
		want       []string
		problem    string
	}{
		{"unlisted_runs", map[string]string{}, []string{"new_case"}, ""},
		{"reasoned_exception", map[string]string{"new_case": "covered by host fault test"}, []string{}, ""},
		{"absent_case", map[string]string{"missing": "retired"}, nil, "exception missing has no offline case"},
		{"empty_reason", map[string]string{"new_case": " "}, nil, "exception new_case has no reason"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := t.TempDir()
			write := func(name string, value any) {
				t.Helper()
				path := filepath.Join(root, name)
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				data, err := json.Marshal(value)
				if err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			c := Case{ID: "new_case", Kind: "judge-checked"}
			c.Input.Mode = "offline"
			c.Input.Form = "synthetic"
			c.Input.SubjectFile = "subject.json"
			base := "docs/specs/conformance/"
			write(base+"cases/new_case/case.json", c)
			subject := map[string]any{"binary": map[string]any{"placeholder": "fill"}, "subject_file_version": "1.5", "commands": []any{map[string]any{"words": []any{}}}}
			write(base+"cases/new_case/subject.json", subject)
			write(base+"cases/new_case/input.json", map[string]any{})
			write(base+"cases/new_case/preimages.json", map[string]any{})
			write(base+"recordings/synthetic.json", map[string]any{"invocations": []any{}})
			write("testdata/offline-case-match.json", tc.exceptions)
			var output bytes.Buffer
			err := writeInputs(root, &output)
			problem := ""
			if err != nil {
				problem = err.Error()
			}
			if problem != tc.problem {
				t.Fatalf("problem %q; want %q", problem, tc.problem)
			}
			if err != nil {
				if output.Len() != 0 {
					t.Fatal("published partial population")
				}
				return
			}
			var rows []struct {
				ID      string         `json:"id"`
				Subject map[string]any `json:"subject"`
			}
			if err := json.Unmarshal(output.Bytes(), &rows); err != nil {
				t.Fatal(err)
			}
			got := []string{}
			for _, row := range rows {
				got = append(got, row.ID)
				if !reflect.DeepEqual(row.Subject, subject) {
					t.Fatalf("subject declarations changed: %v", row.Subject)
				}
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("selected %v; want %v", got, tc.want)
			}
		})
	}
}

// QT6: compare the independent launch oracle with the authored current cases,
// including baselines whose rule digests are filled by the runner.
func TestCurrentCaseCalls(t *testing.T) {
	var output bytes.Buffer
	if err := writeInputs("../..", &output); err != nil {
		t.Fatal(err)
	}
	var rows []struct {
		ID    string `json:"id"`
		Calls []any  `json:"calls"`
	}
	if err := json.Unmarshal(output.Bytes(), &rows); err != nil {
		t.Fatal(err)
	}
	if len(rows) == 0 {
		t.Fatal("no current offline cases evaluated")
	}
	for _, row := range rows {
		var c struct {
			Expect struct {
				Calls []any `json:"calls"`
			} `json:"expect"`
		}
		if err := Read(filepath.Join("../../docs/specs/conformance/cases", row.ID, "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		set := func(calls []any) map[string]int {
			out := map[string]int{}
			for _, call := range calls {
				data, err := json.Marshal(call)
				if err != nil {
					t.Fatal(err)
				}
				out[string(data)]++
			}
			return out
		}
		if !reflect.DeepEqual(set(row.Calls), set(c.Expect.Calls)) {
			t.Errorf("%s call set differs: generated %d, expected %d", row.ID, len(row.Calls), len(c.Expect.Calls))
		}
	}
}
