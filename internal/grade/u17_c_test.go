package grade

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU17cReplayControl(t *testing.T) {
	for _, row := range []struct {
		name         string
		live, replay decide.Outcome
		binary, mcp  string
		cause        string
	}{
		{"HeldToFailed", "held", "not_held", "subject", "mcp", "replay_diverged"},
		{"FailedToHeld", "not_held", "held", "subject", "mcp", "replay_diverged"},
		{"DifferentSubject", "held", "not_held", "changed", "mcp", ""},
		{"DifferentMCP", "held", "not_held", "subject", "changed", ""},
		{"LiveUnobserved", decide.NotObserved, "held", "subject", "mcp", "replay_diverged"},
		{"Unmatched", "held", decide.NotObserved, "subject", "mcp", "not_recorded"},
		{"Override", "not_held", "held", "subject", "mcp", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{ID: "one", Mode: plan.ReplayMode, Subject: plan.Object{}, Preimage: plan.Object{}}
			result := decide.Result{Outcome: row.replay}
			if row.name == "Unmatched" {
				result.Reason = "input_missing"
				result.Cause = "not_recorded"
			}
			if row.name == "Override" {
				ch.Subject["live"] = plan.Object{"personal_args": plan.Object{"placeholder": "Supply arguments"}}
				result = decide.FinalOverride(ch, result)
				if result.Outcome != decide.NotObserved || result.Reason != "placeholder_unfilled" {
					t.Fatalf("override %+v", result)
				}
			}
			checks := []collect.Check{{Plan: ch, Result: result}}
			set := &ReplaySet{Facts: strictjson.Object{"binary_digest": row.binary, "mcp_executable_digest": row.mcp}, Outcomes: map[string]strictjson.Object{"one": {"outcome": string(row.live)}}}
			replayDivergence(checks, set, snapshot{Binary: Executable{Digest: "subject"}, MCPExecutable: &Executable{Digest: "mcp"}})
			got := checks[0].Result
			if row.cause == "replay_diverged" {
				if got.Outcome != decide.NotObserved || got.Reason != "input_missing" || got.Cause != row.cause {
					t.Fatalf("got %+v", got)
				}
			} else if !reflect.DeepEqual(got, result) {
				t.Fatalf("changed %+v into %+v", result, got)
			}
		})
	}
}

func TestU17cRelayEndStanding(t *testing.T) {
	ch := plan.Check{ID: "one", Mode: plan.LiveMode, Subject: plan.Object{"binary": "synthetic", "commands": plan.Array{}}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}}}
	for _, row := range []struct {
		name   string
		result decide.Result
	}{
		{"FalseRed", decide.Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}},
		{"FalseGreen", decide.Result{Outcome: "held", Level: 8}},
		{"Voided", decide.Result{Outcome: decide.NotObserved, Reason: "network_unverifiable", Cause: "unattributed_exchange", Level: 7}},
	} {
		t.Run(row.name, func(t *testing.T) {
			done := []collect.Check{{Plan: ch, Result: row.result}}
			got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{ch}}, done, "relay_fault", observe.Controls{})
			if len(got) != 1 || got[0].Result != row.result {
				t.Fatalf("changed completed standing %+v", got)
			}
		})
	}
	for _, name := range []string{"NeverRun", "KeyLeak", "KeyPlaceholder"} {
		t.Run(name, func(t *testing.T) {
			own := ch
			own.Preimage = plan.Object{"probe": nil, "earlier": plan.Array{}}
			if name != "NeverRun" {
				own.Preimage["family"] = "key_leak"
			}
			if name == "KeyPlaceholder" {
				own.Subject = plan.Object{"binary": plan.Object{"placeholder": "Supply binary"}}
			}
			got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{own}}, nil, "relay_fault", observe.Controls{})[0].Result
			if name == "KeyPlaceholder" {
				if got.Reason != "placeholder_unfilled" || got.Cause != "" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != decide.NotObserved || got.Cause != "relay_fault" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17cRemoteChangeAction(t *testing.T) {
	result := decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "remote_data_changed"}
	actions, _, _ := record.Interim(nil, record.Object{"checks": record.Array{record.Object{"id": "one", "reason": "precondition_unmet"}}}, record.NewMasker(nil, nil), record.ActionContext{LiveResults: map[string]record.Resolution{"one": {Result: result}}})
	want := record.Array{record.Object{"check_id": "one", "dimension": nil, "reason": "precondition_unmet", "action": "The API's data changed between two exchanges the check compares. Declare the varying part volatile, which changes the check's id and needs a new anchor, or record live again; a replay of this recording reproduces the change.", "cause": "remote_data_changed"}}
	if !reflect.DeepEqual(actions, want) {
		t.Fatalf("actions %+v", actions)
	}
}
