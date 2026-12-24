package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestDestructiveToolLaunchBrake(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		ch := plan.Check{Mode: mode, Subject: plan.Object{"live": plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "erase", "destructive": true}}}}}, Preimage: plan.Object{"family": "mcp", "probe": "call"}}
		key := plan.Object{"kind": "tool_call", "tool": "erase"}
		if MayPlanServe(ch, key, []rulebook.Scope{"conformance"}) == nil {
			t.Fatal("destructive tool accepted")
		}
		if err := MayPlanServe(ch, key, []rulebook.Scope{"conformance", "destructive"}); err != nil {
			t.Fatal(err)
		}
	}
}
