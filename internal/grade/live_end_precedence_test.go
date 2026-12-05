package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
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
	got := completeRelayEndChecks(p, done, "recording_bound")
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
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound")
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
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound")
	if len(got) != 2 || got[1].Result.Level != 5 || got[1].Result.Cause != "" {
		t.Fatalf("shared copy use lost before relay end: %+v", got)
	}
	next.Keys = []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 2)}
	got = completeRelayEndChecks(plan.Plan{Checks: []plan.Check{first, next}}, done, "recording_bound")
	if got[1].Result.Cause != "recording_bound" {
		t.Fatal("unrelated copy use affected an unreached check")
	}

}
