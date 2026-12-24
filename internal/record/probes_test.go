package record

import (
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE8: assertions below cover the rules named in the proof ledger.
func TestProbeTargets(t *testing.T) {
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		for _, row := range []struct {
			name     string
			scripted bool
			args     Array
			tier     string
		}{{"live", false, Array{}, "live"}, {"offline", false, Array{"--offline"}, "offline"}, {"scripted", true, Array{}, "scripted"}} {
			t.Run(probe+"/"+row.name, func(t *testing.T) {
				ch := plan.Check{ID: "probe", Required: Object{}, Preimage: Object{"probe": probe}, Keys: []Object{{"words": Array{"list"}, "offline_args": row.args}, {"words": Array{"list", "argument"}, "offline_args": row.args}}}
				doc, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Scripted: row.scripted, Results: map[string]Resolution{"probe": {Result: decide.Result{Outcome: "held"}}}})
				if err != nil {
					t.Fatal(err)
				}
				evidence := object(array(doc["evidence"])[0])
				want := Array{Object{"kind": "invocation", "id": "probe", "tier": row.tier}}
				if !reflect.DeepEqual(evidence["targets"], want) || evidence["tier"] != row.tier {
					t.Fatalf("%#v", evidence)
				}
			})
		}
	}
}

// QE24: assertions below cover the rules named in the proof ledger.
func TestProbeActions(t *testing.T) {
	for _, row := range []struct{ cause, reason, action string }{
		{"ordinary_run_failed", "precondition_unmet", "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids."},
		{"rejection_is_success", "precondition_unmet", "The command turned the flag away with a code its file declares as success. Correct the declared codes, or opt it out."},
		{"flag_check_not_held", "precondition_unmet", "See the unknown-flag check of this command."},
		{"stream_cut", "harness_fault", "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or opt it out."},
	} {
		t.Run(row.cause, func(t *testing.T) {
			ctx := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(row.reason), Cause: row.cause}}}}
			actions, _, _ := Interim(Object{"subject_file_version": "1.3"}, Object{"checks": Array{Object{"id": "a", "reason": row.reason}}}, NewMasker(nil, nil), ctx)
			if len(actions) != 1 || object(actions[0])["cause"] != row.cause || object(actions[0])["action"] != row.action {
				t.Fatalf("%#v", actions)
			}
		})
	}
}

// QE10: assertions below cover the rules named in the proof ledger.
func TestProbeMaximum(t *testing.T) {
	commands := Array{}
	for i := 0; i < 512; i++ {
		commands = append(commands, Object{"words": Array{fmt.Sprintf("c%03d", i)}, "class": "safe", "writes": false, "byte_bound": strictjson.Number("1"), "exit_codes": Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("1")})
	}
	steps := Array{}
	for i := 0; i < 32; i++ {
		checks := Array{}
		for j := 0; j < 64; j++ {
			checks = append(checks, Object{"dimension": "response-correctness", "predicate": "stdout_contains", "expected": Object{"literal": "x"}})
		}
		steps = append(steps, Object{"name": fmt.Sprintf("s%d", i), "words": Array{"c000"}, "budget_seconds": strictjson.Number("1"), "checks": checks})
	}
	sub := Object{"facts": Object{"store_backed": true}, "commands": commands, "runbooks": Array{Object{"name": "book", "steps": steps}}}
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Checks) != 5123 {
		t.Fatalf("checks=%d", len(p.Checks))
	}
	results := map[string]Resolution{}
	for _, ch := range p.Checks {
		results[ch.ID] = Resolution{Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable}}
	}
	doc, _, err := Build(Input{Plan: p, Results: results})
	if err != nil {
		t.Fatal(err)
	}
	if len(array(doc["required"])) != 5123 || len(array(doc["evidence"])) != 5123 || len(strictjson.Write(doc)) > 15*1024*1024 {
		t.Fatal("maximum set does not fit")
	}
}

// QE24: assertions below cover the rules named in the proof ledger.
func TestProbeActionVariants(t *testing.T) {
	for _, version := range []string{"1.0", "1.1", "1.2", "1.3"} {
		for _, cause := range []string{"ordinary_run_failed", "rejection_is_success", "stream_cut", "confined_kill"} {
			t.Run(version+"/"+cause, func(t *testing.T) {
				reason := "precondition_unmet"
				if cause == "stream_cut" {
					reason = "harness_fault"
				}
				if cause == "confined_kill" {
					reason = "network_unverifiable"
				}
				context := ActionContext{Flagged: true, ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "long_argument"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: cause}}}}
				actions, _, _ := Interim(Object{"subject_file_version": version}, Object{"checks": Array{Object{"id": "a", "reason": reason}}}, NewMasker(nil, nil), context)
				if len(actions) != 1 {
					t.Fatal(actions)
				}
				entry := object(actions[0])
				action, ok := entry["action"].(string)
				if !ok {
					t.Fatal(entry)
				}
				if entry["cause"] != cause || !strings.Contains(action, "opt") || strings.Contains(action, "version 1.3") != (version != "1.3") || (cause == "confined_kill" && !strings.Contains(action, "release is not named")) {
					t.Fatalf("%#v", entry)
				}
			})
		}
	}
}
