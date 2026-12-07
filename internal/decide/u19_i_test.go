package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU19CopyHomeFacts(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "bare", "probe": nil, "parameters": plan.Object{}, "expected": nil, "earlier": plan.Array{}}}
	run := observe.Run{CopyChanged: true}
	run.Details.Home.ControlDetected = new(bool)
	got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}})
	if got != (Result{Level: 5, Outcome: NotObserved, Reason: "harness_fault"}) {
		t.Fatal(got)
	}
}

func TestU19DiscoveryOwnRules(t *testing.T) {
	for _, family := range []string{"error_path", "source_label"} {
		t.Run(family, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": family, "probe": "injected_429", "parameters": plan.Object{"arm": "injected_429"}}}
			d := &Discovery{Ran: true, Missing: true, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}}}}}}
			if got := level3(ch, observe.Controls{}, Evidence{Discovery: d}); got != (Result{Level: 3, Outcome: NotObserved, Reason: "precondition_unmet"}) {
				t.Fatal(got)
			}
		})
	}
}

func TestU19DestructiveGenerated(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"write"}, "class": "destructive"}}, "runbooks": plan.Array{}}, Preimage: plan.Object{"family": "error_path"}}
	k := plan.ProbeKey("error_path", "key_unset", plan.Array{"write"}, 1)
	if err := MayPlanServe(ch, k, []rulebook.Scope{"conformance", "destructive"}); err != nil {
		t.Fatal(err)
	}
	if err := MayPlanServe(ch, k, []rulebook.Scope{"conformance"}); err == nil || err.Error() != "QS6: destructive invocation outside allowed runbook scope" {
		t.Fatal(err)
	}
	ch.Mode = plan.OfflineMode
	if err := MayPlanServe(ch, k, []rulebook.Scope{"destructive"}); err == nil {
		t.Fatal("offline generated destructive accepted")
	}
}

func TestU19BoundingTargetSize(t *testing.T) {
	for _, name := range []string{"faulted", "over_bound", "held"} {
		t.Run(name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": "mcp", "probe": "bounding", "parameters": plan.Object{"bound": strictjson.Number("3")}}}
			m := &observe.MCPFacts{Kind: "result", Content: []byte("1234"), Faulted: name == "faulted"}
			if name == "held" {
				m.Content = []byte("123")
			}
			got := mcpResult(ch, Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{MCP: m}}}}})
			want := Outcome("not_held")
			kind := "predicate"
			size := int64(4)
			if name == "held" {
				want = "held"
				kind = ""
				size = 3
			}
			if got.Outcome != want || got.FailureKind != kind || got.TargetSize == nil || *got.TargetSize != size {
				t.Fatalf("%+v size %v", got, got.TargetSize)
			}
		})
	}
}
