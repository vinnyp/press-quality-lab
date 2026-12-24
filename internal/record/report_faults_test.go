package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"strings"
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
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument", "refusal"} {
		t.Run(probe, func(t *testing.T) {
			ctx := ActionContext{ProbeChecks: map[string]plan.Check{"one": {Preimage: Object{"probe": probe}}}, ProbeResults: map[string]Resolution{"one": {Result: decide.Result{Cause: "confined_kill"}}}}
			actions, _, _ := Interim(Object{"subject_file_version": "1.3"}, Object{"checks": Array{Object{"id": "one", "reason": "network_unverifiable"}}}, NewMasker(nil, nil), ctx)
			if len(actions) != 1 || !strings.HasPrefix(actionCheckID(object(actions[0])["action"]), "Cause: confined_kill. ") {
				t.Fatalf("cause missing: %#v", actions)
			}
		})
	}
}
