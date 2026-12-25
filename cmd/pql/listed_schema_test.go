package main

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReportListedSchema(t *testing.T) {
	for _, mode := range []plan.Mode{plan.OfflineMode, plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			declaration := strictjson.Object{"words": strictjson.Array{"erase"}, "class": "destructive", "refusal": strictjson.Object{"args": strictjson.Array{}, "confirm": strictjson.Object{"args": strictjson.Array{"--yes"}, "position": "end"}, "text": "confirmation required"}}
			sub := strictjson.Object{"facts": strictjson.Object{"store_backed": false}, "commands": strictjson.Array{declaration}, "live": strictjson.Object{"commands": strictjson.Array{}, "mcp": "none"}}
			id := strings.Repeat("a", 64)
			p := plan.Plan{Scopes: []rulebook.Scope{"conformance", "destructive"}, Checks: []plan.Check{{ID: id, Preimage: strictjson.Object{"probe": "refusal", "words": strictjson.Array{"erase"}}}}}
			no := false
			results := map[string]record.Resolution{id: {Result: decide.Result{Refusal: &decide.RefusalResult{SeedHasContent: &no}}}}
			listed := record.Listed(p, mode, sub, results, nil)
			report := (grade.Result{Mode: string(mode), Listed: listed}).Report()
			var value map[string]any
			if err := json.Unmarshal(strictjson.Write(report), &value); err != nil {
				t.Fatal(err)
			}
			reportSchema(t, value)
			delete(value, "listed")
			if err := reportSchemaError(t, value); err == nil {
				t.Fatal("report without listed accepted")
			}
		})
	}
}
