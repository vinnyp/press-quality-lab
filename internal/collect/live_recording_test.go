package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type recordingBoundStub struct {
	liveStub
	at int
}

func (s *recordingBoundStub) RecordingBound() bool { return s.at > 0 && len(s.keys) >= s.at }

func TestLiveRecordingBoundKeepsDecidedChecks(t *testing.T) {
	for _, at := range []int{0, 2} {
		sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}
		pre := func(f string) plan.Object {
			return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}
		}
		p := plan.Plan{Checks: []plan.Check{
			{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")},
			{ID: "one", Mode: plan.LiveMode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}},
			{ID: "two", Mode: plan.LiveMode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 2)}},
		}}
		source := &recordingBoundStub{liveStub: liveStub{t: t}, at: at}
		checks, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if len(checks) != 3 || len(source.keys) != 3 {
			t.Fatalf("checks=%d invocations=%d", len(checks), len(source.keys))
		}
		for i, ch := range checks {
			want := decide.Result{Outcome: "held", Level: 8}
			if at > 0 && i > 0 {
				want = decide.Result{Outcome: "not_observed", Reason: "harness_fault", Cause: "recording_bound", Level: 7}
			}
			if ch.Result != want {
				t.Fatalf("bound at=%d check=%s got %+v want %+v", at, ch.Plan.ID, ch.Result, want)
			}
		}
	}
}

func TestLiveRecordingBoundWithoutInvocation(t *testing.T) {
	sub := plan.Object{"binary": "synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{}}}
	pre := func(f string) plan.Object {
		return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": nil}
	}
	p := plan.Plan{Checks: []plan.Check{{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")}, {ID: "store", Mode: plan.LiveMode, Subject: sub, Preimage: pre("store_unchanged")}}}
	for _, at := range []int{0, 1} {
		source := &recordingBoundStub{liveStub: liveStub{t: t}, at: at}
		checks, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		want := decide.Result{Outcome: decide.NotObserved, Reason: "empty_target", Level: 8}
		if at == 1 {
			want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Cause: "recording_bound", Level: 7}
		}
		if len(checks) != 2 || checks[1].Result != want || len(checks[1].Invocations) != 0 {
			t.Fatalf("at=%d checks=%+v", at, checks)
		}
	}
}
