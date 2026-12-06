package grade

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"testing"
)

func TestKeyLeakEvidence(t *testing.T) {
	c := collect.Check{Plan: plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil}}, Result: decide.Result{Outcome: "held"}, KeyLeak: &observe.KeyLeakFacts{ExemptShapes: []observe.Leak{{Place: "stdout", Encoding: "known_shape"}}, KeyFile: "auth"}}
	r, e := checkResolution(c, record.NewMasker(nil, nil))
	if e != nil {
		t.Fatal(e)
	}
	got := subjectObject(subjectObject(r.Observed)["key_leak"])
	if got["key_file"] != "auth" || len(subjectArray(got["exempt_shapes"])) != 1 {
		t.Fatalf("evidence %s", strictjson.Write(r.Observed))
	}
}

type endingKeyLeakSource struct {
	endingLiveSource
	found bool
}

func (s endingKeyLeakSource) KeyLeakEvidence() (observe.KeyLeakFacts, error) {
	return observe.KeyLeakFacts{Found: s.found, RelayFault: true}, nil
}
func TestKeyLeakEarlyRelay(t *testing.T) {
	for _, found := range []bool{false, true} {
		name := "clean"
		if found {
			name = "leak"
		}
		t.Run(name, func(t *testing.T) {
			o, d, _ := frontFixture(t)
			_, approval := frontPlan(t, o, d)
			o.PlanOnly, o.Approve = false, approval
			id := ""
			d.LiveSource = func(p Planned, _ *throwaway.Workspace, _ *record.Masker) (observe.LiveSource, func() error, error) {
				for _, ch := range p.Plan.Checks {
					if ch.Preimage["family"] == "key_leak" {
						id = ch.ID
					}
				}
				return endingKeyLeakSource{endingLiveSource: endingLiveSource{err: &testRelayEnd{err: errors.New("synthetic relay end")}}, found: found}, func() error { return nil }, nil
			}
			var saved store.Record
			d.Write = func(r store.Record) error { saved = r; return nil }
			var out bytes.Buffer
			code, e := Run(o, d, &out)
			if code != 70 || e == nil || id == "" {
				t.Fatalf("end %d %v", code, e)
			}
			var got strictjson.Object
			for _, v := range subjectArray(subjectObject(saved.JudgeInput)["evidence"]) {
				r := subjectObject(v)
				if r["check_id"] == id {
					got = r
				}
			}
			want := "not_observed"
			failure := any(nil)
			if found {
				want = "not_held"
				failure = "predicate"
			}
			if got["outcome"] != want || got["failure_kind"] != failure {
				t.Fatalf("key evidence %v", got)
			}
			if subjectObject(saved.Live["summary"])["complete"] != false {
				t.Fatal("early end published complete")
			}
		})
	}
}
