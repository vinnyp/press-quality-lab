package record

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU10ModeTiers(t *testing.T) {
	// QL2: live and replay claim live, while each target and evidence names its mode.
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		ch := plan.Check{ID: "synthetic-check", Required: Object{}, Preimage: Object{}, Keys: []Object{{"words": Array{"list"}, "offline_args": Array{"--offline"}}}}
		input := Input{Mode: mode, Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{ch.ID: {Result: decide.Result{Outcome: decide.Outcome("held")}}}, Request: "grade", Scope: Array{"conformance"}}
		doc, _, e := Build(input)
		if e != nil {
			t.Fatal(e)
		}
		if doc["claimed_tier"] != "live" {
			t.Fatal(doc["claimed_tier"])
		}
		evidence := array(doc["evidence"])
		if len(evidence) != 1 || object(evidence[0])["tier"] != string(mode) {
			t.Fatal(evidence)
		}
		targets := array(object(evidence[0])["targets"])
		if len(targets) != 1 || object(targets[0])["tier"] != string(mode) {
			t.Fatal(targets)
		}
	}
}
