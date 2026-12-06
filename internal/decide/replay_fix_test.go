package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestReplayCredentialDependency(t *testing.T) {
	declaration := plan.Object{"words": plan.Array{"list"}, "needs_credential": false}
	live := plan.Object{"credentials": plan.Array{plan.Object{"env": plan.Object{"placeholder": "Supply name"}}}, "commands": plan.Array{declaration}}
	ch := plan.Check{Mode: plan.ReplayMode, Subject: plan.Object{"live": live, "commands": plan.Array{plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false}}}, Preimage: plan.Object{"family": "byte_bound", "invocation": plan.Object{"words": plan.Array{"list"}}}}
	if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
		t.Fatalf("independent check %v", got)
	}
	live["cost_unit"] = plan.Object{"placeholder": "Supply unit"}
	declaration["cost_per_call"] = plan.Object{"placeholder": "Supply price"}
	if got := level2(ch, passing(), Evidence{}); got != (Result{}) {
		t.Fatalf("unused pricing %v", got)
	}
	declaration["needs_credential"] = true
	if got := level2(ch, passing(), Evidence{}); got.Reason != "placeholder_unfilled" {
		t.Fatal(got)
	}
}
