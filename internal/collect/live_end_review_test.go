package collect

import (
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type reviewEndingSource struct {
	calls int
	help  string
	end   error
}

func (s *reviewEndingSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *reviewEndingSource) Invoke(k observe.Key, _ observe.Spec, _ observe.LiveInput) (observe.Run, error) {
	if k["family"] == "discovery" {
		help := "Usage: synthetic\n"
		if s.help != "" && len(arrayForReview(k["words"])) == 1 {
			help = s.help
		}
		return observe.Run{Stdout: []byte(help), StdoutSeen: int64(len(help)), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, KnownFastWithin: true}}}, nil
	}
	s.calls++
	if s.calls == 2 {
		return observe.Run{}, s.end
	}
	return observe.Run{Stdout: []byte("ok"), StdoutSeen: 2, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: 1000000000, KnownFastWithin: true}}}, nil
}
func reviewLiveCheck(id string) plan.Check {
	sub := plan.Object{"binary": "synthetic", "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "needs_credential": false}}}}
	return plan.Check{ID: id, Mode: plan.LiveMode, Subject: sub, Preimage: plan.Object{"family": "bare", "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}, Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}
}
func reviewDiscovery() plan.Check {
	ch := reviewLiveCheck("discovery")
	ch.Preimage["family"] = "discovery"
	ch.Keys = nil
	ch.Subject["declared_count"] = strictjson.Number("0")
	return ch
}
func TestLiveServeEndKeepsDecided(t *testing.T) {
	end := errors.New("synthetic relay end")
	s := &reviewEndingSource{end: end}
	p := plan.Plan{Checks: []plan.Check{reviewDiscovery(), reviewLiveCheck("first"), reviewLiveCheck("second")}}
	got, err := CollectLive(p, s, Options{RunDirectory: t.TempDir()})
	if !errors.Is(err, end) || len(got) != 2 || got[1].Plan.ID != "first" || got[1].Result.Outcome != "held" || len(got[1].Invocations) != 1 {
		t.Fatalf("decided checks lost: %+v %v", got, err)
	}
}
func TestLiveStepGuardReturnsOnlyDecided(t *testing.T) {
	first, second, bare := reviewLiveCheck("step-first"), reviewLiveCheck("step-second"), reviewLiveCheck("bare")
	for _, ch := range []*plan.Check{&first, &second} {
		ch.Subject["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "step", "words": plan.Array{}}}}}
		ch.Preimage["family"], ch.Preimage["runbook"], ch.Preimage["step"], ch.Preimage["predicate"] = nil, "book", "step", "stdout_equals"
		ch.Preimage["expected"] = plan.Object{"literal": "ok"}
	}
	second.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"step"}}
	key := plan.LiveStepKey(first.Subject, "book", "step", 1, plan.Array{})
	first.Keys, second.Keys = []plan.Object{key}, []plan.Object{key}
	p := plan.Plan{Checks: []plan.Check{first, second, reviewDiscovery(), bare}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Key: key, Required: []int{0, 1}, BudgetSeconds: strictjson.Number("1")}}}}}
	got, err := CollectLive(p, &reviewEndingSource{}, Options{RunDirectory: t.TempDir()})
	var fault *decide.LiveScaffoldFault
	if !errors.As(err, &fault) || fault.Rule != "QE16" || fault.Cause != "U16a decision unavailable: live authored decision" || len(got) != 2 || got[0].Plan.ID != "discovery" || got[1].Plan.ID != "bare" || got[1].Result.Outcome != "held" {
		t.Fatalf("guard returned unfinished checks: %+v %v", got, err)
	}
}

func TestLiveEarlyEndAppliesOverrides(t *testing.T) {
	for _, kind := range []string{"QS5", "QD3"} {
		t.Run(kind, func(t *testing.T) {
			first := reviewLiveCheck("first")
			source := &reviewEndingSource{end: errors.New("synthetic end")}
			if kind == "QS5" {
				first.Subject["facts"] = plan.Object{"unrelated": plan.Object{"placeholder": "Declare fact"}}
			} else {
				source.help = "Commands:\n  ghost  Synthetic command\n"
			}
			got, err := CollectLive(plan.Plan{Checks: []plan.Check{reviewDiscovery(), first, reviewLiveCheck("second")}}, source, Options{RunDirectory: t.TempDir()})
			if err == nil || len(got) != 2 || got[1].Result.Outcome != decide.NotObserved || got[1].Result.Reason != "placeholder_unfilled" {
				t.Fatalf("%s override lost: %+v %v", kind, got, err)
			}
		})
	}
}

func arrayForReview(v any) plan.Array {
	a, ok := v.(plan.Array)
	if !ok {
		return nil
	}
	return a
}
