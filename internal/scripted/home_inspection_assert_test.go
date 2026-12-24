package scripted

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Source-specific fixtures supply raw facts; assertions on decisions stay untagged.
func assertInspectionDecision(t *testing.T, p plan.Plan, checks []collect.Check, inspection, change, outcome, cause string) {
	t.Helper()
	found := false
	for _, ch := range checks {
		if ch.Plan.Preimage["probe"] != "refusal" {
			continue
		}
		found = true
		r := ch.Result
		if string(r.Outcome) != outcome || r.Cause != cause {
			t.Fatalf("decision: %+v", r)
		}
		if change != "unconfined" && (r.Refusal == nil || r.Refusal.SeedHasContent == nil || !*r.Refusal.SeedHasContent) {
			t.Fatal(r)
		}
		if change == "unconfined" && r.Reason != decide.NetworkUnverifiable {
			t.Fatal(r)
		}
		if change == "start" && r.Reason != "could_not_start" {
			t.Fatal(r)
		}
		if change == "other" && !reflect.DeepEqual(r.Refusal.ChangedPaths, []string{"log"}) {
			t.Fatal(r.Refusal)
		}
		if change == "data" && (r.Refusal.StoreBytesChanged == nil || !*r.Refusal.StoreBytesChanged) {
			t.Fatal(r.Refusal)
		}
		wantRuns := 8
		if change == "unconfined" {
			wantRuns = 6
		}
		if len(ch.Invocations) != wantRuns {
			t.Fatalf("runs: %d", len(ch.Invocations))
		}
		for _, inv := range ch.Invocations {
			refusal, ok := inv.Key["refusal"].(strictjson.Object)
			if !ok {
				t.Fatal("missing refusal role")
			}
			want := inspection == "not_finished" && refusal["role"] == "unconfirmed"
			if refusal["role"] == "unconfirmed" && (change == "data" || change == "other") && len(inv.Run.Details.Home.Changes) != 1 {
				t.Fatal("recorded change dropped")
			}
			if inv.Run.Details.Home.Incomplete != want {
				t.Fatalf("%v incomplete=%v", refusal["role"], inv.Run.Details.Home.Incomplete)
			}
		}
		listed := record.Listed(p, plan.OfflineMode, p.Checks[0].Subject, map[string]record.Resolution{ch.Plan.ID: {Result: r}}, nil)
		refusals, ok := listed["refusals"].(strictjson.Object)
		if !ok {
			t.Fatal("missing refusal listing")
		}
		details, ok := refusals["checks"].(strictjson.Array)
		if !ok || len(details) != 1 {
			t.Fatal(refusals)
		}
		detail, ok := details[0].(strictjson.Object)
		if !ok || detail["seed_has_content"] != true {
			t.Fatal(details[0])
		}
	}
	if !found {
		t.Fatal("refusal was not decided")
	}
}

// QT4: unfinished inspection preserves changes and earlier deciding failures.
func TestHomeInspectionDecision(t *testing.T) {
	for _, row := range []struct{ inspection, change, outcome, cause string }{
		{"", "", "held", ""}, {"finished", "", "held", ""},
		{"not_finished", "", "not_observed", "home_not_inspected"},
		{"not_finished", "other", "not_held", ""},
		{"not_finished", "data", "not_held", ""},
		{"not_finished", "start", "not_observed", ""},
		{"not_finished", "unconfined", "not_observed", ""},
	} {
		t.Run(row.inspection+"/"+row.change, func(t *testing.T) {
			p, checks := collectInspectionFixture(t, row.inspection, row.change)
			assertInspectionDecision(t, p, checks, row.inspection, row.change, row.outcome, row.cause)
		})
	}
}
