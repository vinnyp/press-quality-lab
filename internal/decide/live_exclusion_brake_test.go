package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestMustNotRunLaunchBrake(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list"}}, plan.Object{"words": plan.Array{"list", "drain"}}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"list", "drain"}, "must_not_run": "requires input"}}, "mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "blocked", "must_not_run": "requires input"}}}}}
		for _, key := range []plan.Object{{"kind": "probe", "words": plan.Array{"list", "drain"}}, {"kind": "tool_call", "tool": "blocked"}} {
			ch := plan.Check{Mode: mode, Subject: s, Preimage: plan.Object{"family": "byte_bound"}}
			if MayPlanServe(ch, key, nil) == nil || MayServe(ch, key, nil) == nil {
				t.Fatal("excluded key accepted", key)
			}
			ch.Preimage["family"] = "discovery"
			if err := MayPlanServe(ch, key, nil); err != nil {
				t.Fatal(err)
			}
		}
	}
}
