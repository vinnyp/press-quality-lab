package collect

import (
	"errors"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type liveStub struct {
	t      *testing.T
	keys   []observe.Key
	homes  []string
	inputs []observe.LiveInput
}

func (s *liveStub) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (s *liveStub) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	s.keys = append(s.keys, k)
	s.homes = append(s.homes, spec.HomePath)
	s.inputs = append(s.inputs, in)
	if spec.HomePath == "" {
		s.t.Fatal("invocation has no fresh home")
	}
	if _, ok := k["offline_args"]; ok {
		s.t.Fatal("live key carries offline arguments")
	}
	text := "ok"
	if k["computation"] != nil {
		if spec.HomeKind != "scratch" || in.Credentials != "none" {
			s.t.Fatalf("computation context: %+v %+v", spec, in)
		}
		return observe.Run{Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: "ok"}}, Live: &observe.LiveFacts{}}, nil
	}
	if k["family"] == "discovery" {
		text = "Usage: synthetic\n"
		if spec.HomeKind != "empty" || in.Credentials != "none" || in.Stimulus != "refuse" || spec.BudgetSeconds != 10 {
			s.t.Fatalf("discovery context: %+v %+v", spec, in)
		}
	}
	return observe.Run{Stdout: []byte(text), StdoutSeen: int64(len(text)), Live: &observe.LiveFacts{Timing: observe.LiveTiming{KnownFastWithin: true}}}, nil
}

func TestLiveCommonSequence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			sub := plan.Object{"binary": "bin/synthetic", "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "first", "words": plan.Array{}}}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}
			pre := func(f any) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}, "invocation": nil}
			}
			discovery := plan.Check{ID: "discovery", Mode: mode, Subject: sub, Preimage: pre("discovery")}
			bare := plan.Check{ID: "bare", Mode: mode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}
			bare.Preimage["invocation"] = plan.Object{"words": plan.Array{}, "args": plan.Array{}}
			authored := plan.Check{ID: "authored", Mode: mode, Subject: sub, Preimage: pre(nil)}
			authored.Preimage["runbook"], authored.Preimage["step"], authored.Preimage["predicate"] = "book", "first", "stdout_equals"
			authored.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"/bin/synthetic"}, "budget_seconds": strictjson.Number("1"), "captures": plan.Array{}}}
			authored.Preimage["invocation"] = plan.Object{"words": plan.Array{}, "args": plan.Array{}}
			step := plan.LiveStepKey(sub, "book", "first", 1, plan.Array{})
			authored.Keys = []plan.Object{step}
			p := plan.Plan{Checks: []plan.Check{discovery, bare, authored}, Runbooks: []plan.Runbook{{Steps: []plan.Step{{Key: step, Required: []int{2}}}}}}
			source := &liveStub{t: t}
			checks, err := CollectLive(p, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(checks) != 3 || len(source.keys) != 4 {
				t.Fatalf("checks %d invocations %d", len(checks), len(source.keys))
			}
			for i, ch := range checks {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s: %+v", ch.Plan.ID, ch.Result)
				}
				if !reflect.DeepEqual(ch.Plan.Preimage, p.Checks[i].Preimage) {
					t.Fatal("collection changed preimage")
				}
			}
			if source.homes[0] == source.homes[1] || source.homes[1] == source.homes[2] || source.homes[2] == source.homes[3] {
				t.Fatal("homes reused across probes/runbook")
			}
			if !reflect.DeepEqual(source.keys[0], map[string]any(plan.ProbeKey("discovery", nil, plan.Array{"--help"}, 1))) || !reflect.DeepEqual(source.keys[1], map[string]any(bare.Keys[0])) || !reflect.DeepEqual(source.keys[2], map[string]any(step)) {
				t.Fatalf("sequence: %+v", source.keys)
			}
		})
	}
}

func TestLiveMissingFactsRefused(t *testing.T) {
	source := &liveSource{source: liveMissing{}}
	_, err := source.Observe(observe.Key{}, observe.Spec{})
	var fault *plan.Fault
	if !errors.As(err, &fault) || fault.Rule != "QL8" || fault.Cause != "live source omitted final facts" {
		t.Fatalf("%v", err)
	}
}

type liveMissing struct{}

func (liveMissing) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (liveMissing) Invoke(observe.Key, observe.Spec, observe.LiveInput) (observe.Run, error) {
	return observe.Run{}, nil
}

func TestLiveDiscoveryDecisionDoesNotSkipProbe(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "bare", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	e := decide.Evidence{Discovery: &decide.Discovery{Ran: true, Missing: true}}
	if !mayInvoke(ch, observe.Controls{}, e) {
		t.Fatal("QL43: QD4 skipped the invocation")
	}
	ch.Subject["binary"] = plan.Object{"placeholder": "Supply the binary."}
	if mayInvoke(ch, observe.Controls{}, e) {
		t.Fatal("QS5: placeholder invocation served")
	}
}
