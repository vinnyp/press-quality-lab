package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestRowsActionContext(t *testing.T) {
	for _, mode := range []string{"offline", "live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			checks := []collect.Check{{Plan: plan.Check{ID: "rows", Mode: plan.Mode(mode)}, Result: decide.Result{Outcome: decide.NotObserved, Reason: "empty_target", Cause: "zero_rows"}}}
			context := actionContext(Result{Mode: mode}, checks, observe.Controls{})
			actions, _, _ := record.Interim(nil, record.Object{"checks": record.Array{record.Object{"id": "rows", "reason": "empty_target"}}}, nil, context)
			if len(actions) != 1 {
				t.Fatal(actions)
			}
			item, ok := actions[0].(record.Object)
			if !ok {
				t.Fatal("action shape")
			}
			expected := "Seed data the command returns, or declare why its rows may be empty."
			if mode != "offline" {
				expected = "Grade against an account whose data the command returns, or declare why its rows may be empty."
			}
			if item["cause"] != "zero_rows" || item["action"] != expected {
				t.Fatal(item)
			}
		})
	}
}

func TestRowsMayBeEmptyProjection(t *testing.T) {
	for _, family := range []string{"byte_bound", "determinism", "mcp"} {
		t.Run(family, func(t *testing.T) {
			size := int64(2)
			pre := plan.Object{"family": family, "probe": nil, "parameters": plan.Object{"bound": strictjson.Number("10")}}
			if family == "mcp" {
				pre["probe"] = "bounding"
			}
			ch := collect.Check{Plan: plan.Check{Mode: plan.LiveMode, Rows: &plan.RowPolicy{MayBeEmpty: true}, Preimage: pre}, Result: decide.Result{Outcome: "held", TargetSize: &size}, Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte("[]"), StdoutSeen: 2}}}}
			got, err := checkResolution(ch, nil)
			if err != nil {
				t.Fatal(err)
			}
			if got.TargetSize != nil {
				t.Fatalf("non empty_satisfiable check has target size %v", got.TargetSize)
			}
		})
	}
}

func TestRowsSurviveReplayControl(t *testing.T) {
	counts := &decide.RowCounts{CheckID: "one", Runs: []decide.RunRowCount{{Run: 1, Count: 2}}}
	checks := []collect.Check{{Plan: plan.Check{ID: "one"}, Result: decide.Result{Outcome: "held", Rows: counts}}}
	set := &ReplaySet{Facts: strictjson.Object{"binary_digest": "binary"}, Outcomes: map[string]strictjson.Object{"one": {"outcome": "not_held"}}}
	replayDivergence(checks, set, snapshot{Binary: Executable{Digest: "binary"}})
	if checks[0].Result.Cause != "replay_diverged" || checks[0].Result.Rows != counts {
		t.Fatalf("%+v", checks[0].Result)
	}
}
