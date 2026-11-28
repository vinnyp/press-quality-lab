//go:build necessity_test

package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestPlantedInvocationBudgetReplay(t *testing.T) {
	// QS6, QE2, QP10: Serve receives the multi-command preimage without a budget workaround.
	var budgets []int
	f := &homeFake{controls: goodControls(), run: func(_ observe.Key, s observe.Spec) (observe.Run, error) {
		budgets = append(budgets, s.BudgetSeconds)
		return cleanLoopRun(), nil
	}}
	homes, ch := homeFixture(t, f)
	ch.Preimage = plan.Object{"probe": "planted_secret", "budget_seconds": nil, "parameters": plan.Object{"commands": plan.Array{
		plan.Object{"words": plan.Array{"account"}, "budget_seconds": strictjson.Number("30")},
		plan.Object{"words": plan.Array{"count"}, "budget_seconds": strictjson.Number("7")},
	}}}
	ch.Subject["runbooks"] = plan.Array{}
	ch.Subject["commands"] = plan.Array{
		plan.Object{"words": plan.Array{"account"}, "class": "safe", "writes": false},
		plan.Object{"words": plan.Array{"count"}, "class": "safe", "writes": false},
	}
	p := plan.Plan{SubjectDirectory: homes.directory, Checks: []plan.Check{ch}}
	for _, command := range []string{"account", "count"} {
		key := homeKey("planted")
		key["words"] = plan.Array{command}
		if _, err := Serve(p, f, ch, plan.Object(key), Options{RunDirectory: t.TempDir()}); err != nil {
			t.Fatal(err)
		}
	}
	if !reflect.DeepEqual(budgets, []int{30, 7}) {
		t.Fatalf("served budgets %v want [30 7]", budgets)
	}
}
