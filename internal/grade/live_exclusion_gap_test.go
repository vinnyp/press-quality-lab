package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// QL36, QL68: fixed gaps survive home changes and a relay end.
func TestExclusionGapSurvivesHomeAndRelay(t *testing.T) {
	ch := plan.Check{ID: "gap", Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "exclusion", "probe": "gap", "earlier": plan.Array{}}}
	want := decide.Resolve(ch, observe.Controls{}, decide.Evidence{})
	checks := []collect.Check{{Plan: ch, Result: want}}
	_, err := applyLiveHomeGuard(checks, &finalHomeGuard{paths: []string{"changed"}}, strictjson.Object{})
	if err != nil {
		t.Fatal(err)
	}
	if checks[0].Result != want {
		t.Fatal(checks[0].Result)
	}
	got := completeRelayEndChecks(plan.Plan{Checks: []plan.Check{ch}}, nil, "relay_fault", observe.Controls{})
	if len(got) != 1 || got[0].Result != want {
		t.Fatal(got)
	}
}
