package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestListedRefusalEarlyResolution(t *testing.T) {
	for _, level := range []int{1, 5} {
		for _, runs := range []string{"made", "unconfined", "absent"} {
			made := runs == "made"
			sub := Object{"subject_file_version": "1.3", "commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": Object{}}}, "runbooks": Array{}}
			ch := plan.Check{ID: "refusal", Subject: sub, Keys: []plan.Object{{}}, Preimage: Object{"probe": "refusal", "words": Array{"erase"}, "parameters": Object{}, "earlier": Array{}}}
			f := &observe.RefusalFacts{SeedHasContent: true}
			yes := true
			if runs != "absent" {
				f.Unconfirmed = &observe.Invocation{Run: observe.Run{Markers: observe.Markers{Confinement: made}}}
				f.Confirmed = &observe.Invocation{Run: observe.Run{End: observe.End{Signal: 9}, Markers: observe.Markers{Confinement: made}}}
				f.ConfirmedHome = &observe.RefusalComparison{ControlDetected: &yes, RemovedSeedPaths: []string{"records"}}
				f.UnconfirmedHome = &observe.RefusalComparison{DataPaths: []string{"store"}}
			}
			controls := observe.Controls{}
			if level == 5 {
				controls = observe.Controls{ConfinementApplied: true, SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}}
			}
			r := decide.Resolve(ch, controls, decide.Evidence{Refusal: f, Discovery: &decide.Discovery{}})
			want := level
			if runs == "unconfined" {
				want = 1 // QO1 decides first.
			}
			if r.Level != want {
				t.Fatalf("level %d: %+v", level, r)
			}
			got := Listed(plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{ch}}, plan.OfflineMode, sub, map[string]Resolution{ch.ID: {Result: r}}, nil)
			row := object(array(object(got["refusals"])["checks"])[0])
			if made {
				if row["confirmed_killed"] != true || row["confirmed_removed_file"] != true || row["store_bytes_changed"] != true {
					t.Fatalf("made runs: %#v", row)
				}
			} else if row["confirmed_killed"] != nil || row["confirmed_removed_file"] != nil || row["store_bytes_changed"] != nil {
				t.Fatalf("%s runs: %#v", runs, row)
			}
		}
	}
}
