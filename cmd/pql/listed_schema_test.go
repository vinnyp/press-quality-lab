package main

import (
	"encoding/json"
	"reflect"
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
	// QE23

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

// listedReports gives one report for each mode whose listed member, as the engine
// writes it, holds every member version 1.5 of the collection adds.
func listedReports(t *testing.T) map[plan.Mode]map[string]any {
	t.Helper()
	type object = strictjson.Object
	type array = strictjson.Array
	location := func(more object) object {
		out := object{"format": "json", "pointer": "/items"}
		for key, value := range more {
			out[key] = value
		}
		return out
	}
	sub := object{
		"facts": object{"store_backed": true},
		"commands": array{
			object{"words": array{"read"}, "class": "safe", "rows": object{
				"offline": location(nil), "live": location(object{"single_record": true}),
				"store": location(object{"may_be_empty": "The store may be empty."}), "may_be_empty": "The account may be empty."}},
			object{"words": array{"erase"}, "class": "destructive", "refusal": object{"args": array{"--id", "7"},
				"confirm": object{"args": array{"--yes"}, "position": "end"}, "preview": "would remove rows"}},
		},
		"offline": array{object{"applies_to": array{array{"read"}, array{}}, "args": array{}, "env": object{}, "stdin": "synthetic input\nshort\n"}},
		"live":    object{"commands": array{}, "mcp": "none", "sync": "none"},
	}
	preview, read := strings.Repeat("a", 64), strings.Repeat("b", 64)
	offline := []plan.Check{
		{ID: preview, Preimage: object{"probe": "refusal", "words": array{"erase"}}},
		{ID: read, Preimage: object{"probe": "byte_bound", "words": array{"read"}}},
	}
	live := []plan.Check{{ID: read, Preimage: object{"family": "byte_bound", "probe": nil, "invocation": object{"words": array{"read"}, "args": array{}}}}}
	masked := map[string]record.Resolution{
		strings.Repeat("c", 64): {Result: decide.Result{ReplayMask: &decide.ReplayMaskDetail{Guarded: "synthetic exchange", LiveOutcome: "none"}}},
		strings.Repeat("d", 64): {Result: decide.Result{ReplayMask: &decide.ReplayMaskDetail{Marked: "synthetic exchange", LiveOutcome: "not_held", NextAction: "This check was also red in the live grade."}}},
		strings.Repeat("e", 64): {Result: decide.Result{ReplayMask: &decide.ReplayMaskDetail{Marked: "synthetic exchange", LiveOutcome: "held", NextAction: "A response this check depends on holds a mask, which may be the cause. A live grade settles it."}}},
	}
	out := map[plan.Mode]map[string]any{}
	for _, row := range []struct {
		mode    plan.Mode
		checks  []plan.Check
		results map[string]record.Resolution
	}{{plan.OfflineMode, offline, nil}, {plan.LiveMode, live, nil}, {plan.ReplayMode, live, masked}} {
		p := plan.Plan{Scopes: []rulebook.Scope{"conformance", "destructive"}, Checks: row.checks}
		report := (grade.Result{Mode: string(row.mode), Listed: record.Listed(p, row.mode, sub, row.results, nil)}).Report()
		var value map[string]any
		if err := json.Unmarshal(strictjson.Write(report), &value); err != nil {
			t.Fatal(err)
		}
		out[row.mode] = value
	}
	return out
}

// listedAt follows member names and list positions from a report's listed member.
func listedAt(t *testing.T, report map[string]any, path ...any) any {
	t.Helper()
	value := report["listed"]
	for _, step := range path {
		switch step := step.(type) {
		case string:
			node, ok := value.(map[string]any)
			if !ok {
				t.Fatalf("no object at %v", path)
			}
			if value, ok = node[step]; !ok {
				t.Fatalf("no member %s in %v", step, path)
			}
		case int:
			list, ok := value.([]any)
			if !ok || step >= len(list) {
				t.Fatalf("no item %d in %v", step, path)
			}
			value = list[step]
		}
	}
	return value
}

// QE23, QE25: the report's schema accepts what the engine lists in each mode, and
// refuses each member of version 1.5 when it is missing, unknown or misstated.
func TestReportListedMembers(t *testing.T) {
	for mode, report := range listedReports(t) {
		t.Run("control_"+string(mode), func(t *testing.T) { reportSchema(t, report) })
	}
	const settle = "A response this check depends on holds a mask, which may be the cause. A live grade settles it."
	for _, row := range []struct {
		name   string
		mode   plan.Mode
		parent []any
		member string
		held   any
		bad    any
	}{
		{"preview_kind", plan.OfflineMode, []any{"refusals", "checks", 0}, "kind", "preview", "warning"},
		{"previews", plan.OfflineMode, []any{"refusals"}, "previews", 1.0, -1.0},
		{"offline_unused", plan.OfflineMode, []any{"rows"}, "unused", []any{}, nil},
		{"unused_reason", plan.LiveMode, []any{"rows", "unused", 0}, "reason", "no_sync", "other"},
		{"empty_description", plan.LiveMode, []any{"rows", "may_be_empty", 0}, "description", "live", "remote"},
		{"empty_reason", plan.LiveMode, []any{"rows", "may_be_empty", 0}, "reason", "The account may be empty.", ""},
		{"empty_inherited", plan.LiveMode, []any{"rows", "may_be_empty", 0}, "inherited", true, "yes"},
		{"location_description", plan.LiveMode, []any{"rows", "locations", 0}, "description", "live", "remote"},
		{"guarded", plan.ReplayMode, []any{"masks", "guarded", 0}, "live_outcome", "none", "unknown"},
		{"guarded_exchange", plan.ReplayMode, []any{"masks", "guarded", 0}, "exchange", "synthetic exchange", ""},
		{"marked_red_live", plan.ReplayMode, []any{"masks", "marked", 0}, "next_action", "This check was also red in the live grade.", settle},
		{"marked_other_live", plan.ReplayMode, []any{"masks", "marked", 1}, "next_action", settle, "This check was also red in the live grade."},
		{"stdin_bytes", plan.OfflineMode, []any{"stdin", 1}, "bytes", 22.0, "22"},
		{"stdin_short_part", plan.OfflineMode, []any{"stdin", 1}, "short_part", true, nil},
	} {
		for _, defect := range []string{"missing", "misstated", "unknown_member"} {
			t.Run(row.name+"_"+defect, func(t *testing.T) {
				report := listedReports(t)[row.mode]
				parent, ok := listedAt(t, report, row.parent...).(map[string]any)
				if !ok || !reflect.DeepEqual(parent[row.member], row.held) {
					t.Fatalf("engine gave %#v, want %s %#v", parent, row.member, row.held)
				}
				reportSchema(t, report)
				switch defect {
				case "missing":
					delete(parent, row.member)
				case "misstated":
					parent[row.member] = row.bad
				case "unknown_member":
					parent["unlisted"] = true
				}
				if err := reportSchemaError(t, report); err == nil {
					t.Fatal("invalid report accepted")
				}
			})
		}
	}
	for _, member := range []string{"masks", "stdin"} {
		t.Run(member+"_absent", func(t *testing.T) {
			report := listedReports(t)[plan.LiveMode]
			listed, ok := report["listed"].(map[string]any)
			if !ok || listed[member] != nil {
				t.Fatal("live grade must hold null", report)
			}
			reportSchema(t, report)
			delete(listed, member)
			if err := reportSchemaError(t, report); err == nil {
				t.Fatal("report without the member accepted")
			}
		})
	}
}
