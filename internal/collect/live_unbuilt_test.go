package collect

import (
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveUnbuiltDecisionFault(t *testing.T) {
	for _, family := range []string{"bare", "source_label"} {
		t.Run(family, func(t *testing.T) {
			sub := plan.Object{"binary": "bin/synthetic", "runbooks": plan.Array{}, "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("1")}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": false}}}}
			pre := func(f string) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0")}}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}, "budget_seconds": strictjson.Number("1")}
			}
			discovery := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")}
			ch := plan.Check{ID: "probe", Mode: plan.LiveMode, Subject: sub, Preimage: pre(family), Keys: []plan.Object{plan.ProbeKey(family, nil, plan.Array{}, 1)}}
			if family == "source_label" {
				ch.Preimage["probe"] = "injected_429"
				ch.Keys = []plan.Object{plan.ProbeKey(family, "injected_429", plan.Array{}, 1)}
			}
			source := &liveStub{t: t}
			checks, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, ch}}, source, Options{RunDirectory: t.TempDir()})
			if family == "bare" {
				if err != nil || len(checks) != 2 || checks[1].Result.Outcome != "held" {
					t.Fatalf("positive control %v %+v", err, checks)
				}
				return
			}
			var fault *plan.Fault
			if !errors.As(err, &fault) || fault.Rule != "QE16" || fault.Cause != "U16 decision unavailable: live source_label decision" {
				t.Fatalf("fault=%v", err)
			}
			if len(source.keys) != 1 || source.keys[0]["family"] != "discovery" {
				t.Fatalf("unfinished check invoked source: %v", source.keys)
			}
		})
	}
}

func TestLiveDeterminismFreshHomes(t *testing.T) {
	ch := plan.Check{ID: "determinism", Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"read"}, "needs_credential": true}}}}, Preimage: plan.Object{"family": "determinism", "invocation": plan.Object{"words": plan.Array{"read"}, "args": plan.Array{}}}}
	source := newHomeSource(plan.Plan{Checks: []plan.Check{ch}}, nil, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := source.close(); err != nil {
			t.Error(err)
		}
	}()
	first, err := source.prepare(ch, plan.ProbeKey("determinism", nil, plan.Array{"read"}, 1), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.prepare(ch, plan.ProbeKey("determinism", nil, plan.Array{"read"}, 2), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.HomePath == "" || second.HomePath == "" || first.HomePath == second.HomePath || first.HomeKind != "seed" || second.HomeKind != "seed" {
		t.Fatalf("homes %+v %+v", first, second)
	}
}

func TestLiveAuthoredDecisionFaults(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(plan.Object)
	}{
		{"request_equals", func(p plan.Object) { p["predicate"] = "request_equals" }},
		{"request_sequence", func(p plan.Object) { p["predicate"] = "request_sequence" }},
		{"compares", func(p plan.Object) {
			p["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"first", "second"}}}
		}},
		{"reads", func(p plan.Object) {
			p["expected"] = plan.Object{"reads": plan.Array{"first"}}
		}},
		{"tool", func(p plan.Object) { p["invocation"] = plan.Object{"tool": "list", "arguments": plan.Object{}} }},
	} {
		t.Run(row.name, func(t *testing.T) {
			sub := plan.Object{"binary": "bin/synthetic", "declared_count": strictjson.Number("0"), "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": false}}}, "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "first", "words": plan.Array{}}}}}}
			base := func() plan.Check {
				return plan.Check{ID: "authored", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": nil, "probe": nil, "earlier": plan.Array{}, "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}, "runbook": "book", "step": "first", "budget_seconds": strictjson.Number("1")}}
			}
			// The unchanged authored check reaches the ordinary predicate.
			if got := decide.Resolve(base(), observe.Controls{}, decide.Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}}}}}}); got.Fault != nil {
				t.Fatalf("control: %+v", got)
			}
			controlSource := &liveStub{t: t}
			controlPlan := plan.Plan{Checks: []plan.Check{base()}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Key: plan.LiveStepKey(sub, "book", "first", 1, plan.Array{}), Required: []int{0}}}}}}
			control, controlErr := CollectLive(controlPlan, controlSource, Options{RunDirectory: t.TempDir()})
			if controlErr != nil || len(control) != 1 || control[0].Result.Outcome != "held" || len(controlSource.keys) != 1 {
				t.Fatalf("collection control: %v %+v keys=%v", controlErr, control, controlSource.keys)
			}
			ch := base()
			row.change(ch.Preimage)
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000}}}}}})
			assertAuthoredFault(t, got.Fault)
			discovery := base()
			discovery.ID, discovery.Preimage["family"] = "discovery", "discovery"
			bare := base()
			bare.ID = "bare"
			bare.Preimage["family"] = "bare"
			bare.Keys = []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}
			source := &liveStub{t: t}
			checks, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, bare, ch}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Key: plan.LiveStepKey(sub, "book", "first", 1, plan.Array{}), Required: []int{2}}}}}}, source, Options{RunDirectory: t.TempDir()})
			assertAuthoredFault(t, err)
			if len(source.keys) != 2 || source.keys[0]["family"] != "discovery" || source.keys[1]["family"] != "bare" {
				t.Fatalf("unfinished authored check invoked source: %v", source.keys)
			}
			if len(checks) != 2 || checks[1].Plan.ID != "bare" || checks[1].Result.Outcome != "held" {
				t.Fatalf("completed check lost: %+v", checks)
			}
		})
	}
}

func assertAuthoredFault(t *testing.T, err error) {
	t.Helper()
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QE16" || fault.Cause != "U16a decision unavailable: live authored decision" {
		t.Fatalf("authored fault: %v", err)
	}
}
