//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSteeringSeedCosts(t *testing.T) {
	source := t.TempDir()
	fixture := filepath.Join(steeringKit, "cases", "case-018")
	for _, name := range []string{"listing.json", "script.json", "subject.json"} {
		data, err := os.ReadFile(filepath.Join(fixture, name))
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(source, name), data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	second := u19Read(t, filepath.Join(source, "subject.json"))
	object(second["steering"])["model"] = "claude-opus-5-5"
	data, err := json.Marshal(second)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(source, "opus.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
	c := u19Read(t, filepath.Join(fixture, "case.json"))
	pool := func(condition any, cost any) any {
		return map[string]any{"prompt": "find-listing", "condition": condition, "trials": []any{map[string]any{"repeat": 1, "outcome": "held", "end": "result", "cost": cost}}}
	}
	c["seed"] = map[string]any{"frozen": "current", "pools": []any{
		pool("current", nil),
		pool(map[string]any{"edit": map[string]any{"subject_file": "opus.json"}}, nil),
		pool("current", "0.1"),
	}}
	root := filepath.Join(t.TempDir(), "trials")
	steeringSeed(t, source, filepath.Join(source, "subject.json"), root, c, strings.Repeat("a", 64))
	tree := steeringStore(t, root)
	launches, observations := 0, 0
	for name, value := range tree {
		doc := object(value)
		if strings.HasSuffix(name, "/launch.json") {
			launches++
			want := "5.78"
			if doc["model"] == "claude-opus-5-5" {
				want = "11.06"
			}
			if doc["worst_case"] != want {
				t.Errorf("launch %v worst_case: got %v want %s", doc["launch"], doc["worst_case"], want)
			}
		}
		if strings.HasSuffix(name, "/observation.json") {
			observations++
			var reported any
			charged := "5.78"
			if doc["plan_model"] == "claude-opus-5-5" {
				charged = "11.06"
			}
			if doc["launch"] == json.Number("3") {
				reported, charged = "0.1", "0.1"
			}
			got, present := doc["cost_reported"]
			if !present || got != reported {
				t.Errorf("observation %v cost_reported: got %v (present %t) want %v", doc["launch"], got, present, reported)
			}
			if doc["cost_charged"] != charged {
				t.Errorf("observation %v cost_charged: got %v want %s", doc["launch"], doc["cost_charged"], charged)
			}
		}
	}
	if launches != 3 || observations != 3 {
		t.Fatalf("got %d launches and %d observations, want 3 each", launches, observations)
	}
}
