package collect

import (
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveUnbuiltDecisionFault(t *testing.T) {
	for _, family := range []string{"bare", "error_path"} {
		t.Run(family, func(t *testing.T) {
			sub := plan.Object{"binary": "bin/synthetic", "runbooks": plan.Array{}, "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("1")}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": false}}}}
			pre := func(f string) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0")}}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}, "budget_seconds": strictjson.Number("1")}
			}
			discovery := plan.Check{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")}
			ch := plan.Check{ID: "probe", Mode: plan.LiveMode, Subject: sub, Preimage: pre(family), Keys: []plan.Object{plan.ProbeKey(family, nil, plan.Array{}, 1)}}
			if family == "error_path" {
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
			if !errors.As(err, &fault) || fault.Rule != "QE16" || fault.Cause != "U15 decision unavailable: live error_path decision" {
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
