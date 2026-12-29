package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

// A check decided early, here because the private copy changed (QH8), still
// lists what its runs showed, and lists nothing for runs that were not made.
func TestListedRefusalEarlyResolution(t *testing.T) {
	for _, made := range []bool{true, false} {
		sub := Object{"subject_file_version": "1.5", "commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "changes_remote": false, "refusal": Object{}}}, "runbooks": Array{}}
		ch := plan.Check{ID: "refusal", Subject: sub, Keys: []plan.Object{{}}, Preimage: Object{"probe": "refusal", "words": Array{"erase"}, "parameters": Object{}, "earlier": Array{}}}
		f := &observe.RefusalFacts{SeedHasContent: true}
		yes := true
		if made {
			f.Unconfirmed = &observe.Invocation{}
			f.Confirmed = &observe.Invocation{Run: observe.Run{End: observe.End{Signal: 9}}}
			f.ConfirmedHome = &observe.RefusalComparison{ControlDetected: &yes, RemovedSeedPaths: []string{"records"}}
			f.UnconfirmedHome = &observe.RefusalComparison{DataPaths: []string{"store"}}
		}
		r := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Refusal: f, Discovery: &decide.Discovery{}})
		if r.Level != 5 || r.Outcome != decide.NotObserved {
			t.Fatalf("made %v: %+v", made, r)
		}
		got := Listed(plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{ch}}, plan.OfflineMode, sub, map[string]Resolution{ch.ID: {Result: r}}, nil)
		row := object(array(object(got["refusals"])["checks"])[0])
		for _, name := range []string{"confirmed_killed", "confirmed_removed_file", "store_bytes_changed"} {
			if made && row[name] != true || !made && row[name] != nil {
				t.Fatalf("made %v: %s: %#v", made, name, row)
			}
		}
	}
}
