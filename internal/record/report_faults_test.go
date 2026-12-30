package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestListedPlaceholderSeedUnknown(t *testing.T) {
	sub := Object{"seed": Object{"placeholder": "Supply a seed."}, "commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": Object{}}}}
	ch := plan.Check{ID: "one", Subject: sub, Preimage: Object{"probe": "refusal", "words": Array{"erase"}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{ch}}
	got := Listed(p, plan.OfflineMode, sub, map[string]Resolution{"one": {Result: decide.Result{Outcome: decide.NotObserved}}}, nil)
	row := object(array(object(got["refusals"])["checks"])[0])
	if row["seed_has_content"] != nil {
		t.Fatalf("placeholder became a known seed: %#v", row)
	}
}

func TestProbeKillActionNamesCause(t *testing.T) {
	assertOfflineNetworkRejected(t, ActionContext{Flagged: true, InvocationCauses: map[string]Cause{"a": ConfinedKill}})
}
