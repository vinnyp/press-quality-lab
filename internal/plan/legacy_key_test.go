package plan

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestCurrentRecordingKeys(t *testing.T) {
	paths, err := filepath.Glob(filepath.Join("../..", kitpath.Current, "recordings", "*.json"))
	if err != nil {
		t.Fatal(err)
	}
	if len(paths) != 104 {
		t.Fatalf("recordings=%d", len(paths))
	}
	for _, legacyPath := range paths {
		path := filepath.Join("../..", kitpath.Current, "recordings", filepath.Base(legacyPath))
		legacyRaw, err := os.ReadFile(legacyPath)
		if err != nil {
			t.Fatal(err)
		}
		var legacy struct {
			Invocations []struct {
				Key map[string]any `json:"key"`
			} `json:"invocations"`
		}
		if err := json.Unmarshal(legacyRaw, &legacy); err != nil {
			t.Fatal(err)
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("fixture JSON")
		}
		for _, earlier := range legacy.Invocations {
			if _, present := earlier.Key["refusal"]; present {
				continue
			}
			if _, present := earlier.Key["stdin"]; present {
				continue
			}
			var item any
			for _, candidate := range arr(obj(v)["invocations"]) {
				var key map[string]any
				if err := json.Unmarshal(strictjson.Write(obj(candidate)["key"]), &key); err != nil {
					t.Fatal(err)
				}
				if reflect.DeepEqual(key, earlier.Key) {
					item = candidate
					break
				}
			}
			if item == nil {
				t.Fatalf("%s: legacy invocation missing or changed: %v", filepath.Base(path), earlier.Key)
			}
			key := obj(obj(item)["key"])
			var want bytes.Buffer
			encoder := json.NewEncoder(&want)
			encoder.SetEscapeHTML(false)
			if err := encoder.Encode(key); err != nil {
				t.Fatal(err)
			}
			if _, present := key["refusal"]; present {
				t.Fatal("legacy recording gained refusal key")
			}
			if key["computation"] != nil {
				comp := Object{"argv": key["computation"], "budget_seconds": strictjson.Number("1"), "captures": Array{}, "declared_files": Array{}}
				s := Object{"runbooks": Array{Object{"name": key["runbook"], "steps": Array{Object{"name": key["step"], "words": Array{"read"}, "checks": Array{Object{"dimension": "response-correctness", "predicate": "stdout_json_equals", "expected": Object{"computation": comp}}}}}}}}
				p, err := Build(Input{Subject: s, Files: map[string][]byte{text(arr(key["computation"])[0]): []byte("synthetic")}, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
				if err != nil {
					t.Fatal(err)
				}
				found := false
				for _, ch := range p.Checks {
					for _, got := range ch.Keys {
						if got["computation"] != nil {
							if !bytes.Equal(strictjson.Write(got), want.Bytes()) {
								t.Fatalf("%s: changed computation key", filepath.Base(path))
							}
							found = true
						}
					}
				}
				if !found {
					t.Fatal("computation key was not built")
				}
				continue
			}
			words := arr(key["words"])
			env := Object{}
			for _, name := range arr(key["env"]) {
				env[text(name)] = "synthetic"
			}
			s := Object{"commands": Array{Object{"words": words}}, "offline": Array{Object{"applies_to": Array{words}, "args": key["offline_args"], "env": env}}}
			got := SubjectKey(s, words, text(key["home"]), key["runbook"], key["step"])
			if !bytes.Equal(strictjson.Write(got), want.Bytes()) {
				t.Fatalf("%s: changed legacy key", filepath.Base(path))
			}
		}
	}
}
