package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aSeedReachesStep(t *testing.T) {
	p := u16aMixedPlan(t, plan.LiveMode)
	live := discoveryObject(p.Checks[0].Subject["live"])
	live["sync"] = plan.Object{"seed_records": plan.Object{"argv": plan.Array{"compute"}, "budget_seconds": strictjson.Number("1")}}
	// Keep the first CLI step; the seed source supplies synthetic computation data.
	p.Checks = p.Checks[:2]
	p.Runbooks[0].Steps = p.Runbooks[0].Steps[:1]
	params := live["sync"]
	discoveryObject(params)["command"] = plan.Array{"read"}
	discoveryObject(params)["requests"] = "not_pinned"
	p.Checks = append(p.Checks, plan.Check{ID: "sync", Mode: plan.LiveMode, Subject: p.Checks[0].Subject, Preimage: plan.Object{"family": "sync", "probe": "run", "parameters": params, "expected": nil, "earlier": plan.Array{}}, Keys: []plan.Object{plan.ProbeKey("sync", "run", plan.Array{"read"}, 1)}})
	source := &syncSeedStub{liveStub: liveStub{t: t}}
	got, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("checks %+v", got)
	}
	var captures []observe.Invocation
	found := false
	for _, check := range got {
		if check.Plan.ID == "checkfirst" {
			found = true
			if check.Result.Outcome != "held" {
				t.Fatalf("step %+v", check.Result)
			}
			captures = check.Captures
		}
	}
	if !found || len(captures) != 1 || captures[0].Key["computation"] == nil || captures[0].Run.Details.Printed == nil {
		t.Fatalf("seed capture %+v", captures)
	}
	if !strictjson.EqualJSON(captures[0].Run.Details.Printed.Value, plan.Array{plan.Object{"key": strictjson.Number("1"), "field": "first"}, plan.Object{"key": strictjson.Number("2"), "field": "second"}, plan.Object{"key": strictjson.Number("3"), "field": "third"}}) {
		t.Fatal("seed value changed")
	}
}
