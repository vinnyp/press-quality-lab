package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

type leakSequenceSource struct {
	liveStub
	read  bool
	final bool
}

func (s *leakSequenceSource) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	r, e := s.liveStub.Invoke(k, spec, in)
	if k["family"] == "bare" {
		s.read = true
	}
	return r, e
}
func (s *leakSequenceSource) KeyLeakEvidence() (observe.KeyLeakFacts, error) {
	s.final = true
	return observe.KeyLeakFacts{Found: s.read}, nil
}
func TestKeyLeakDeferred(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			sub := plan.Object{"runbooks": plan.Array{}, "declared_count": strictjson.Number("0"), "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}
			pre := func(f string) plan.Object {
				return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}
			}
			d := plan.Check{ID: "discovery", Mode: mode, Subject: sub, Preimage: pre("discovery")}
			k := plan.Check{ID: "scan", Mode: mode, Subject: sub, Preimage: pre("key_leak")}
			b := plan.Check{ID: "bare", Mode: mode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}}
			b.Preimage["invocation"] = plan.Object{"words": plan.Array{}}
			src := &leakSequenceSource{liveStub: liveStub{t: t}}
			got, e := CollectLive(plan.Plan{Checks: []plan.Check{d, k, b}}, src, Options{RunDirectory: t.TempDir()})
			if e != nil || len(got) != 3 {
				t.Fatalf("checks %v err %v", got, e)
			}
			if !src.final || !src.read || got[1].Result.Outcome != "not_held" || got[1].KeyLeak == nil || len(src.keys) != 2 {
				t.Fatalf("scan %+v keys %v", got[1], src.keys)
			}
		})
	}
}
