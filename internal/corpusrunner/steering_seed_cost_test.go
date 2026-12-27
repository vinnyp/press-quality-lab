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
		end := "result"
		if cost == nil {
			end = "timeout"
		}
		return map[string]any{"prompt": "find-listing", "condition": condition, "trials": []any{map[string]any{"repeat": 1, "outcome": "held", "end": end, "cost": cost}}}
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
			model, want := "claude-sonnet-5-5", "5.78"
			if doc["launch"] == json.Number("2") {
				model, want = "claude-opus-5-5", "11.06"
			}
			if doc["model"] != model {
				t.Errorf("launch %v model: got %v want %s", doc["launch"], doc["model"], model)
			}
			if doc["worst_case"] != want {
				t.Errorf("launch %v worst_case: got %v want %s", doc["launch"], doc["worst_case"], want)
			}
		}
		if strings.HasSuffix(name, "/observation.json") {
			observations++
			var reported any
			model, charged := "claude-sonnet-5-5", "5.78"
			if doc["launch"] == json.Number("2") {
				model, charged = "claude-opus-5-5", "11.06"
			}
			if doc["plan_model"] != model {
				t.Errorf("observation %v plan_model: got %v want %s", doc["launch"], doc["plan_model"], model)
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

	t.Run("CrashOpus", func(t *testing.T) {
		c := u19Read(t, filepath.Join(fixture, "case.json"))
		object(list(c["steps"])[0])["subject_file"] = "opus.json"
		c["seed"] = map[string]any{
			"frozen": "current",
			"crash":  []any{map[string]any{"after": "sent", "prompt": "find-listing"}},
		}
		root := filepath.Join(t.TempDir(), "trials")
		steeringSeed(t, source, filepath.Join(source, "opus.json"), root, c, strings.Repeat("a", 64))
		launches := 0
		for name, value := range steeringStore(t, root) {
			if !strings.HasSuffix(name, "/launch.json") {
				continue
			}
			launches++
			doc := object(value)
			for key, want := range map[string]any{"launch": json.Number("1"), "model": "claude-opus-5-5", "worst_case": "11.06"} {
				if doc[key] != want {
					t.Errorf("crash launch %s: got %v want %v", key, doc[key], want)
				}
			}
		}
		if launches != 1 {
			t.Fatalf("got %d crash launches, want 1", launches)
		}
	})
}

// LS41, LS42: synthetic seeds charge the new models' exact worst-case dollars.
func TestSteeringNewModelSeedCosts(t *testing.T) {
	for _, row := range []struct{ name, model, worst string }{
		{"sonnet_5_6", "claude-sonnet-5-6", "5.78"},
		{"opus_5_6", "claude-opus-5-6", "11.06"},
	} {
		t.Run(row.name, func(t *testing.T) {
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
			file := u19Read(t, filepath.Join(source, "subject.json"))
			object(file["steering"])["model"] = row.model
			data, err := json.Marshal(file)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(source, "subject.json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			for _, crash := range []bool{false, true} {
				c := u19Read(t, filepath.Join(fixture, "case.json"))
				seed := map[string]any{"frozen": "current"}
				if crash {
					seed["crash"] = []any{map[string]any{"after": "sent", "prompt": "find-listing"}}
				} else {
					seed["pools"] = []any{map[string]any{"prompt": "find-listing", "condition": "current", "trials": []any{map[string]any{"repeat": 1, "outcome": "held", "end": "timeout", "cost": nil}}}}
				}
				c["seed"] = seed
				root := filepath.Join(t.TempDir(), "trials")
				steeringSeed(t, source, filepath.Join(source, "subject.json"), root, c, strings.Repeat("a", 64))
				launches, observations := 0, 0
				for name, value := range steeringStore(t, root) {
					doc := object(value)
					if strings.HasSuffix(name, "/launch.json") {
						launches++
						if doc["model"] != row.model || doc["worst_case"] != row.worst {
							t.Fatalf("crash=%t launch: %v", crash, doc)
						}
					}
					if strings.HasSuffix(name, "/observation.json") {
						observations++
						if doc["plan_model"] != row.model || doc["cost_reported"] != nil || doc["cost_charged"] != row.worst {
							t.Fatalf("observation: %v", doc)
						}
					}
				}
				wantObservations := 1
				if crash {
					wantObservations = 0
				}
				if launches != 1 || observations != wantObservations {
					t.Fatalf("crash=%t got %d launches, %d observations", crash, launches, observations)
				}
			}
		})
	}
}
