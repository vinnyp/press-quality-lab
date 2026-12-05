package grade

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestRelayEndPrecedence(t *testing.T) {
	first := plan.Check{ID: "first", Mode: plan.LiveMode, Subject: plan.Object{"binary": "synthetic", "commands": plan.Array{}}, Preimage: plan.Object{"probe": nil, "family": "bare", "earlier": plan.Array{}, "invocation": plan.Object{"words": plan.Array{}}}}
	second := first
	second.ID = "second"
	second.Subject = plan.Object{"binary": plan.Object{"placeholder": "Declare binary"}}
	third := first
	third.ID = "third"
	third.Preimage = plan.Object{"probe": nil, "family": nil, "earlier": plan.Array{"first"}}
	p := plan.Plan{Checks: []plan.Check{first, second, third}}
	done := []collect.Check{{Plan: first, Result: decide.Result{Outcome: "not_held", Level: 8}}}
	got := completeRelayEndChecks(p, done, "recording_bound", observe.Controls{})
	if len(got) != 3 || got[1].Result.Reason != "placeholder_unfilled" || got[1].Result.Cause != "" || got[2].Result.Reason != "earlier_step_failed" {
		t.Fatalf("early precedence: %+v", got)
	}
}

func TestRelayEndUsesPreOverrideStanding(t *testing.T) {
	first := plan.Check{ID: "first", Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}}}
	next := first
	next.ID = "next"
	next.Preimage = plan.Object{"probe": nil, "earlier": plan.Array{"first"}}
	done := []collect.Check{{Plan: first, Result: decide.Result{Outcome: decide.NotObserved, Reason: "placeholder_unfilled", Level: 8}, BeforeOverride: decide.Result{Outcome: "held", Level: 8}}}
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound", observe.Controls{})
	if len(got) != 2 || got[1].Result.Cause != "recording_bound" {
		t.Fatalf("override changed QA7 standing: %+v", got)
	}
}

func TestRelayEndKeepsSharedCopyUse(t *testing.T) {
	key := plan.ProbeKey("bare", nil, plan.Array{}, 1)
	first := plan.Check{ID: "first", Mode: plan.LiveMode, Subject: plan.Object{"binary": "synthetic"}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}}, Keys: []plan.Object{key}}
	next := first
	next.ID = "next"
	done := []collect.Check{{Plan: first, Result: decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 5}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: observe.Run{CopyChanged: true}}}}}
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound", observe.Controls{})
	if len(got) != 2 || got[1].Result.Level != 5 || got[1].Result.Cause != "" {
		t.Fatalf("shared copy use lost before relay end: %+v", got)
	}
	next.Keys = []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 2)}
	got = completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound", observe.Controls{})
	if got[1].Result.Cause != "recording_bound" {
		t.Fatal("unrelated copy use affected an unreached check")
	}

}

func TestRelayEndTwoUnreachedSteps(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "first", "words": plan.Array{}}, plan.Object{"name": "next", "words": plan.Array{}}}}}}
	first := plan.Check{ID: "first", Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"probe": nil, "family": nil, "runbook": "book", "step": "first", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}}}}
	next := first
	next.ID = "next"
	next.Preimage = plan.Object{"probe": nil, "family": nil, "runbook": "book", "step": "next", "earlier": plan.Array{"first"}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}}}
	p := plan.Plan{Checks: []plan.Check{first, next}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Required: []int{0}}, {Required: []int{1}}}}}}
	for _, cause := range []string{"relay_fault", "recording_bound"} {
		got := completeRelayEndChecks(p, nil, cause, observe.Controls{})
		if len(got) != 2 {
			t.Fatalf("got %d checks", len(got))
		}
		for _, ch := range got {
			if ch.Result.Outcome != decide.NotObserved || ch.Result.Reason != "harness_fault" || ch.Result.Cause != cause {
				t.Fatalf("unreached %s: %+v", ch.Plan.ID, ch.Result)
			}
		}
	}
}

type relayEndAfterFirst struct{ calls int }

func (*relayEndAfterFirst) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *relayEndAfterFirst) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	s.calls++
	if s.calls > 1 {
		return observe.Run{}, errors.New("synthetic relay end")
	}
	return observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, KnownFastWithin: true}}}, nil
}
func TestCollectedRelayEndKeepsPreOverrideStanding(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "facts": plan.Object{"unused": plan.Object{"placeholder": "Supply fact"}}, "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "first", "words": plan.Array{}}, plan.Object{"name": "next", "words": plan.Array{}}}}}}
	var checks []plan.Check
	var steps []plan.Step
	for i, name := range []string{"first", "next"} {
		key := plan.LiveStepKey(sub, "book", name, i+1, plan.Array{})
		earlier := plan.Array{}
		if i > 0 {
			earlier = plan.Array{"first"}
		}
		checks = append(checks, plan.Check{ID: name, Mode: plan.LiveMode, Subject: sub, Keys: []plan.Object{key}, Preimage: plan.Object{"probe": nil, "family": nil, "runbook": "book", "step": name, "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}, "parameters": plan.Object{}, "earlier": earlier, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}, "budget_seconds": strictjson.Number("1")}})
		steps = append(steps, plan.Step{Key: key, Required: []int{i}})
	}
	p := plan.Plan{Checks: checks, Runbooks: []plan.Runbook{{Steps: steps}}}
	source := &relayEndAfterFirst{}
	done, err := collect.CollectLive(p, source, collect.Options{RunDirectory: t.TempDir()})
	if err == nil || source.calls != 2 || len(done) != 1 {
		t.Fatalf("collection: calls=%d done=%+v err=%v", source.calls, done, err)
	}
	if done[0].Result.Reason != "placeholder_unfilled" || done[0].BeforeOverride.Outcome != "held" {
		t.Fatalf("standing: %+v", done[0])
	}
	got := completeRelayEndChecks(p, done, "relay_fault", observe.Controls{})
	if len(got) != 2 || got[1].Result.Cause != "relay_fault" {
		t.Fatalf("completion: %+v", got)
	}
}

func TestRelayEndUnorderedChecks(t *testing.T) {
	first := plan.Check{ID: "first", Mode: plan.LiveMode, Subject: plan.Object{"binary": plan.Object{"placeholder": "declare"}}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}}}
	next := plan.Check{ID: "next", Mode: plan.LiveMode, Subject: plan.Object{"binary": "synthetic"}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{"first"}}}
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{next, first}}, nil, "recording_bound", observe.Controls{})
	if got[0].Result.Reason != "earlier_step_failed" {
		t.Fatalf("unordered earlier standing: %+v", got)
	}
}

func TestRelayEndLiveControls(t *testing.T) {
	ch := plan.Check{ID: "one", Mode: plan.LiveMode, Subject: plan.Object{"binary": "synthetic", "commands": plan.Array{}}, Preimage: plan.Object{"probe": nil, "earlier": plan.Array{}}}
	controls := observe.Controls{SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true}
	want := decide.Result{Outcome: "not_observed", Reason: "harness_fault", Cause: "relay_fault", Level: 8}
	for _, control := range []observe.Controls{{}, controls} {
		got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{ch}}, nil, "relay_fault", control)
		if len(got) != 1 || got[0].Result != want {
			t.Fatalf("live relay controls: %+v", got)
		}
	}
}
