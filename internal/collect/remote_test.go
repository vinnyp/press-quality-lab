package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestLeftOutMakesNoResult(t *testing.T) {
	source := &fake{controls: goodControls()}
	check := plan.Check{ID: "remote", Subject: plan.Object{"runbooks": plan.Array{}, "commands": plan.Array{plan.Object{"words": plan.Array{"erase"}}}}, Required: plan.Object{"id": "remote", "kind": "plain"}, Preimage: plan.Object{"probe": "bare", "earlier": plan.Array{}}, Remote: plan.CallMark{LeftOut: true}, Keys: []plan.Object{{"words": plan.Array{"erase"}}}}
	checks, err := Collect(plan.Plan{Checks: []plan.Check{check}}, source, Options{RunDirectory: t.TempDir()})
	if err != nil || len(checks) != 0 || source.observations != 0 {
		for _, check := range checks {
			t.Errorf("left-out evidence outcome=%q", check.Result.Outcome)
		}
		t.Fatalf("results %v err %v calls %d", checks, err, source.observations)
	}
}
