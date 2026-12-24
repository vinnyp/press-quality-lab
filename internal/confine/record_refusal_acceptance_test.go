//go:build necessity_test

package confine_test

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestBehaviourRefusalAcceptance(t *testing.T) {
	var keys []observe.Key
	var invocations []any
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		key := observe.Key{"refusal": map[string]any{"command": []any{"remove"}, "role": role, "env": map[string]any{}}}
		keys = append(keys, key)
		runs := []any{}
		for range 5 {
			run := parityRecording(t, parityFixture)
			if role == "unconfirmed" || role == "confirmed" {
				behaviourAs[map[string]any](run["home_changes"])["control_detected"] = false
			}
			runs = append(runs, run)
		}
		invocations = append(invocations, map[string]any{"key": map[string]any(key), "unconfined": nil, "confined": runs})
	}
	facts, err := behaviourReadPlan([]byte(`{"form":"sample","violating":true,"invocations":[]}`), "sample")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		var row struct {
			Key          observe.Key `json:"key"`
			Violates     bool        `json:"violates"`
			Budget       json.Number `json:"budget_seconds"`
			StoreControl *bool       `json:"store_control"`
			Planted      *bool       `json:"planted"`
		}
		no := false
		row.Key = key
		row.StoreControl = &no
		row.Planted = &no
		facts.Invocations = append(facts.Invocations, row)
	}
	record := map[string]any{"violating": true, "invocations": invocations}
	if err := behaviourRecordingAcceptance(facts, record, nil); err != nil {
		t.Fatal(err)
	}
	inv := behaviourAs[map[string]any](invocations[1])
	inv["unconfined"] = behaviourAs[[]any](inv["confined"])[0]
	if err := behaviourRecordingAcceptance(facts, record, nil); err == nil {
		t.Fatal("accepted unconfined refusal")
	}
	inv["unconfined"] = nil
	read := behaviourAs[map[string]any](behaviourAs[[]any](behaviourAs[map[string]any](invocations[0])["confined"])[0])
	home := behaviourAs[map[string]any](read["home_changes"])
	home["changes"] = []any{map[string]any{"path": "log"}}
	if err := behaviourRecordingAcceptance(facts, record, nil); err == nil {
		t.Fatal("accepted read-back changes")
	}
	home["changes"] = []any{}
	home["control_detected"] = false
	if err := behaviourRecordingAcceptance(facts, record, nil); err == nil {
		t.Fatal("accepted read-back control")
	}

}

func TestBehaviourRefusalContext(t *testing.T) {
	const value = "synthetic-refusal-value"
	subject := plan.Object{"declared_count": strictjson.Number("2"), "runbooks": plan.Array{}, "commands": plan.Array{
		plan.Object{"words": plan.Array{"remove"}, "class": "destructive", "writes": true, "budget_seconds": strictjson.Number("9"), "refusal": plan.Object{"args": plan.Array{"item"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirm removal", "env": plan.Object{"SYNTHETIC_KEY": value}, "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}},
		plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("3")},
	}}
	p, err := plan.Build(plan.Input{Subject: subject, SubjectDirectory: t.TempDir(), Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
	if err != nil {
		t.Fatal(err)
	}
	var ch plan.Check
	for _, candidate := range p.Checks {
		if candidate.Preimage["probe"] == "refusal" {
			ch = candidate
		}
	}
	if len(ch.Keys) != 8 {
		t.Fatal("missing refusal check")
	}
	rows := []any{}
	keys := []observe.Key{}
	for i, key := range ch.Keys {
		budget := 3
		if i == 1 || i == 3 || i == 4 {
			budget = 9
		}
		rows = append(rows, map[string]any{"key": key, "budget_seconds": budget, "store_control": false, "planted": false})
		keys = append(keys, observe.Key(key))
	}
	facts, err := behaviourReadPlan([]byte(parityJSON(map[string]any{"form": "sample", "invocations": rows})), "sample")
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range keys {
		context, reason := behaviourContext(t, p, facts, key)
		if reason != "" || len(context.Keys) != 8 || context.Preimage["probe"] != "refusal" {
			t.Fatalf("context: %s", reason)
		}
	}
	digest := fmt.Sprintf("%x", sha256.Sum256([]byte(value)))
	encoded := parityJSON(keys)
	if !strings.Contains(encoded, `"SYNTHETIC_KEY":"`+digest+`"`) || strings.Contains(encoded, value) {
		t.Fatal("declared environment value written instead of digest")
	}
	badKey := observe.Key{}
	for name, item := range keys[0] {
		badKey[name] = item
	}
	badKey["refusal"] = map[string]any{"command": []any{"remove"}, "role": "read_first", "env": map[string]any{"SYNTHETIC_KEY": value}}
	if _, reason := behaviourContext(t, p, facts, badKey); reason == "" {
		t.Fatal("accepted literal environment value in recording key")
	}
	facts.Invocations = facts.Invocations[:7]
	if _, reason := behaviourContext(t, p, facts, keys[0]); reason == "" {
		t.Fatal("accepted missing role")
	}
}
