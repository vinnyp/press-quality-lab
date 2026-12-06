package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestRound2DiscoveryRequestMissing(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"declared_count": strictjson.Number("0")}, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	d := &Discovery{Ran: true, Missing: true, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}, Exchanges: []observe.Exchange{{Refusal: "discovery"}}}}}}}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d}); got != (Result{Level: 8, Outcome: NotObserved, Reason: "precondition_unmet", Cause: "discovery_request"}) {
		t.Fatal(got)
	}
	ch.Preimage["family"] = "bare"
	ch.Preimage["parameters"] = plan.Object{}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: d, Invocations: []observe.Invocation{{Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}}}}}}); got != (Result{Level: 7, Outcome: "not_held", FailureKind: "wrong_exit"}) {
		t.Fatal(got)
	}
}

func TestRound2GeneratedQD4(t *testing.T) {
	for _, f := range []string{"determinism", "key_leak"} {
		ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": nil, "family": f, "expected": plan.Object{"literal": "authored-only"}}}
		if got := level3(ch, observe.Controls{}, Evidence{Discovery: &Discovery{Ran: true, Missing: true}}); got != (Result{Level: 3, Outcome: NotObserved, Reason: "precondition_unmet"}) {
			t.Fatal(f, got)
		}
		if got := authoredFields(ch, Evidence{}, Result{Outcome: "held"}); got.Expected != nil {
			t.Fatal(got)
		}
	}
}

func TestRound2NaturalEnd(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	for _, end := range []observe.End{{}, {EngineKilled: true}, {EngineKilled: true, Code: 1}, {EngineKilled: true, Signal: 11}, {EngineKilled: true, Signal: 15}, {EngineKilled: true, SignalName: "SIGKILL"}} {
		r := observe.Run{End: end, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 3 * time.Second, KnownFastWithin: true}}}
		want := Result{}
		if end.Code == 1 {
			want = Result{Level: 7, Outcome: "not_held", FailureKind: "wrong_exit"}
		}
		if end.Signal != 0 || end.SignalName != "" {
			want = Result{Level: 7, Outcome: "not_held", FailureKind: "crashed"}
		}
		if end.EngineKilled && (end.Signal == 9 || end.SignalName == "SIGKILL") {
			want = Result{Level: 7, Outcome: NotObserved, Reason: "harness_fault"}
		}

		if got := liveInvocationOutcome(ch, r, Evidence{}); got != want {
			t.Fatalf("%+v: %+v want %+v", end, got, want)
		}
	}
	// Slow or remote-failed controls do not turn a natural delayed exit into a
	// budget event. The source cleared both stop flags when the group had ended.
	for _, remote := range []bool{false, true} {
		r := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, Elapsed: 3 * time.Second, Deadline: 2 * time.Second, RemoteFailed: remote}}}
		if got := liveInvocationOutcome(ch, r, Evidence{}); got != (Result{}) {
			t.Fatal(got)
		}
	}
	// A loop stop is insufficient when the final relay deadline extended past it.
	r := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, OverBudget: true, Elapsed: time.Second, Deadline: 2 * time.Second, KnownFastWithin: true}}}
	if got := liveInvocationOutcome(ch, r, Evidence{}); got != (Result{}) {
		t.Fatal(got)
	}
	r.Live.Timing.RemoteFailed = true
	if got := liveInvocationOutcome(ch, r, Evidence{}); got != (Result{}) {
		t.Fatal(got)
	}
}

func TestRound2RunbookPerGradeAndTool(t *testing.T) {
	cmd := plan.Object{"words": plan.Array{"write"}, "class": "safe", "writes": true}
	live := plan.Object{"words": plan.Array{"write"}, "per_grade_arg": plan.Object{"flag": "--run"}}
	sub := plan.Object{"commands": plan.Array{cmd}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{live}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"call": plan.Object{"tool": "other"}}, plan.Object{"call": plan.Object{"words": plan.Array{"write"}}}}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: sub}
	key := plan.LiveStepKey(sub, "book", "write", 2, plan.Array{"write", "--run={PER_GRADE}"})
	if err := MayPlanServe(ch, key, nil); err != nil {
		t.Fatal(err)
	}
	// A tool call's missing words must not select a destructive bare command.
	sub["commands"] = append(array(sub["commands"]), plan.Object{"words": plan.Array(nil), "class": "destructive"})
	if err := MayPlanServe(ch, key, nil); err != nil {
		t.Fatal(err)
	}
	live["local_writes"] = plan.Object{"placeholder": "Supply writes."}
	if err := MayServe(ch, key, nil); err == nil || err.Error() != "QS5: placeholder live invocation" {
		t.Fatal(err)
	}
}
