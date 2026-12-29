package decide

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestRefusalKeyScopeBrake(t *testing.T) {
	ch := plan.Check{Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"read"}, "class": "safe"}}, "runbooks": plan.Array{}}, Preimage: plan.Object{"probe": "byte_bound"}}
	key := plan.Object{"words": plan.Array{"read"}, "refusal": plan.Object{"role": "read_first"}}
	var fault *plan.Fault
	if err := MayPlanServe(ch, key, nil); !errors.As(err, &fault) || fault.Rule != "QS6" {
		t.Fatalf("refusal key without destructive scope: %v", err)
	}
	if err := MayPlanServe(ch, key, []rulebook.Scope{"destructive"}); err != nil {
		t.Fatal(err)
	}
}

func TestRefusalZeroExitCut(t *testing.T) {
	ch, f := refusalFixture()
	object(ch.Preimage["parameters"])["exit_codes"] = plan.Array{strictjson.Number("3")}
	f.Unconfirmed.Run.End.Code = 0
	f.Unconfirmed.Run.StderrCut = true
	r := level7(ch, passing(), Evidence{Refusal: f})
	if r.Outcome != "held" {
		t.Fatalf("zero exit cannot hide a crash: %+v", r)
	}
}

func TestRefusalResolveRetainsDetail(t *testing.T) {
	for _, level := range []int{7, 5} {
		t.Run(string(rune('0'+level)), func(t *testing.T) {
			ch, f := refusalFixture()
			ch.Subject = plan.Object{"commands": plan.Array{}, "runbooks": plan.Array{}}
			ch.Preimage["earlier"] = plan.Array{}
			ch.Preimage["expected"] = nil
			ch.Keys = []plan.Object{{}}
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ConfirmedHome.RemovedSeedPaths = []string{"record"}
			f.ReadConfirmed.Run.Stdout = nil
			c := passing()
			if level == 7 {
				f.ReadLast.Run.GroupLeft = true
			} else {
				c.PrivateCopyUnchanged = false
			}
			r := Resolve(ch, c, Evidence{Refusal: f, Discovery: &Discovery{}})
			d := r.Refusal
			if r.Level != level || d == nil || d.SeedHasContent == nil || !*d.SeedHasContent || d.ConfirmedKilled == nil || !*d.ConfirmedKilled || d.ConfirmedRemovedSeed == nil || !*d.ConfirmedRemovedSeed || d.StoreBytesChanged == nil || !*d.StoreBytesChanged || d.ReadConfirmedDiffered == nil || !*d.ReadConfirmedDiffered || d.KillOnly {
				t.Fatalf("result %+v detail %+v", r, d)
			}
			f.Confirmed = nil
			f.ReadConfirmed = nil
			r = Resolve(ch, c, Evidence{Refusal: f, Discovery: &Discovery{}})
			if r.Refusal == nil || r.Refusal.ConfirmedKilled != nil || r.Refusal.ConfirmedRemovedSeed != nil || r.Refusal.ReadConfirmedDiffered != nil {
				t.Fatalf("unmade runs: %+v", r.Refusal)
			}
		})
	}
}
