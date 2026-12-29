package judge

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

// The sealed 1.0 corpus is the compatibility oracle, including rejected inputs.
func TestVersionsAgreeOnPublished10(t *testing.T) {
	inputs, err := filepath.Glob("../../docs/specs/judge-1.0/cases/*/input.json")
	if err != nil {
		t.Fatal(err)
	}
	if len(inputs) != 383 {
		t.Fatalf("case count %d", len(inputs))
	}
	for _, path := range inputs {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		old, oldCode := Judge(data)
		current, currentCode := Judge11(data)
		// New anchor entries carry the producing version too. Replaced and
		// carried entries remain unchanged, so normalize only freshly made entries.
		v, ok := readDocument(current, nil)
		if !ok {
			t.Fatalf("%s: invalid output", path)
		}
		o := obj(v)
		if o["rulebook_version"] != "1.1" {
			t.Fatalf("%s: version %v", path, o["rulebook_version"])
		}
		o["rulebook_version"] = "1.0"
		if o["anchor"] != nil && obj(o["anchor"])["baseline"] != nil {
			for _, entry := range arr(obj(obj(o["anchor"])["baseline"])["entries"]) {
				e := obj(entry)
				input, valid := readDocument(data, nil)
				if !valid {
					t.Fatal("invalid corpus input")
				}
				// Scope membership is literal from rulebook §3, independently
				// of the judge's replaced list or scope helper.
				made := false
				d := str(e["dimension"])
				for _, scope := range arr(obj(input)["scope"]) {
					switch scope {
					case "conformance":
						made = made || d != "destructive-guard" && d != "cli-mcp-parity" && d != "steering" && d != "tool-description-efficacy"
					case "destructive":
						made = made || d == "destructive-guard"
					case "steering":
						made = made || d == "steering"
					case "compare":
						made = made || d == "tool-description-efficacy"
					}
				}
				if !made {
					var original object
					for _, entry := range arr(obj(obj(input)["baseline"])["entries"]) {
						if obj(entry)["check_id"] == e["check_id"] {
							original = obj(entry)
						}
					}
					if original == nil || !bytes.Equal(write(e), write(original)) {
						t.Fatalf("%s: carried entry changed: %s", path, write(e))
					}
				}
				if made && e["rulebook_version"] == "1.1" {
					e["rulebook_version"] = "1.0"
				}
			}
		}
		if oldCode != currentCode || !bytes.Equal(old, write(o)) {
			t.Fatalf("%s: versions differ\n1.0 %s\n1.1 %s", path, old, write(o))
		}
	}
}
