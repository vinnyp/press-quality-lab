package judge

import (
	"bytes"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// The sealed expectations are the compatibility oracle; no old judge is run.
func TestJudge11MatchesStored10(t *testing.T) {
	inputs, err := filepath.Glob("../../docs/specs/judge-1.0/cases/*/input.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 383 {
		t.Fatalf("case count %d", len(inputs))
	}
	for _, path := range inputs {
		t.Run(filepath.Base(filepath.Dir(path)), func(t *testing.T) {
			data, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			input, valid := readDocument(data, nil)
			if valid {
				for _, c := range maybeArray(maybeObject(input)["required"]) {
					for _, key := range []string{"not_run", "surface"} {
						if _, exists := maybeObject(c)[key]; exists {
							t.Skip("uses a new field")
						}
					}
				}
				for _, e := range maybeArray(maybeObject(maybeObject(input)["baseline"])["entries"]) {
					if maybeObject(e)["rulebook_version"] != "1.0" {
						t.Skip("baseline uses another version")
					}
				}
			}
			output, code := Judge(data)
			value, ok := readDocument(output, nil)
			if !ok {
				t.Fatal("invalid output")
			}
			actual := maybeObject(value)
			if actual["rulebook_version"] != "1.1" {
				t.Fatal("wrong version")
			}
			actual["rulebook_version"] = "1.0"
			for _, e := range maybeArray(maybeObject(maybeObject(actual["anchor"])["baseline"])["entries"]) {
				if maybeObject(e)["rulebook_version"] == "1.1" {
					maybeObject(e)["rulebook_version"] = "1.0"
				}
			}
			data, err = os.ReadFile(filepath.Join(filepath.Dir(path), "case.json"))
			if err != nil {
				t.Fatal(err)
			}
			stored, ok := readDocument(data, nil)
			if !ok {
				t.Fatal("invalid expectation")
			}
			expect := maybeObject(maybeObject(stored)["expect"])
			if expect["exit_code"] != number(strconv.Itoa(code)) {
				t.Fatalf("exit %d want %v", code, expect["exit_code"])
			}
			compareStored(t, "", expect, actual)
		})
	}
}

// Stored cases select fields and select list entries by their wire identity.
func compareStored(t *testing.T, path string, want, got any) {
	t.Helper()
	if w, ok := want.(object); ok {
		if a, ok := got.(array); ok {
			identity := map[string]string{"checks": "id", "dimensions": "dimension", "groups": "group", "comparison.entries": "check_id", "anchor.replaced": "check_id", "anchor.baseline": "check_id"}[path]
			if identity == "" {
				t.Fatalf("%s: unexpected list", path)
			}
			indexed := object{}
			for _, entry := range a {
				indexed[str(maybeObject(entry)[identity])] = entry
			}
			for id, expected := range w {
				actual, exists := indexed[id]
				if expected == nil {
					if exists {
						t.Fatalf("%s.%s: should be absent", path, id)
					}
					continue
				}
				if !exists {
					t.Fatalf("%s.%s: missing", path, id)
				}
				compareStored(t, path+"."+id, expected, actual)
			}
			return
		}
		g := maybeObject(got)
		for key, expected := range w {
			actual, exists := g[key]
			if strings.HasSuffix(key, "_count") {
				items := g[strings.TrimSuffix(key, "_count")]
				if key == "baseline_count" {
					items = maybeObject(g["baseline"])["entries"]
				}
				actual = number(strconv.Itoa(len(maybeArray(items))))
				exists = true
			}
			next := key
			if path != "" {
				next = path + "." + key
			}
			if next == "anchor.baseline" && expected != nil {
				actual = maybeObject(actual)["entries"]
			}
			if !exists {
				t.Fatalf("%s: missing", next)
			}
			compareStored(t, next, expected, actual)
		}
		return
	}
	if !bytes.Equal(write(want), write(got)) {
		t.Fatalf("%s: got %s want %s", path, write(got), write(want))
	}
}

func maybeObject(v any) object {
	o, ok := v.(object)
	if !ok {
		return nil
	}
	return o
}
func maybeArray(v any) array {
	a, ok := v.(array)
	if !ok {
		return nil
	}
	return a
}
