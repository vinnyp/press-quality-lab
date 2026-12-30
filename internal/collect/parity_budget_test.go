package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestPlantedInvocationBudget(t *testing.T) {
	// QS6, QE2, QP10: each planted command uses its own budget; an authored budget remains unchanged.
	ch := plan.Check{Preimage: plan.Object{"probe": "planted_secret", "budget_seconds": nil, "parameters": plan.Object{"commands": plan.Array{
		plan.Object{"words": plan.Array{"account"}, "budget_seconds": strictjson.Number("30")},
		plan.Object{"words": plan.Array{"count"}, "budget_seconds": strictjson.Number("7")},
	}}}}
	for _, row := range []struct{ name, command, want string }{{"Account", "account", "30"}, {"Count", "count", "7"}} {
		t.Run(row.name, func(t *testing.T) {
			if got := invocationBudget(ch, plan.Object{"words": plan.Array{row.command}}); got != strictjson.Number(row.want) {
				t.Fatalf("budget %v want %s", got, row.want)
			}
		})
	}

	// Exercise the production Collect wiring as well as the budget lookup.
	var budgets []int
	fake := &homeFake{controls: goodControls(), run: func(k observe.Key, spec observe.Spec) (observe.Run, error) {
		if k["home"] == "empty" {
			if len(discoveryArray(k["words"])) == 1 {
				return help("Commands:\n  account  desc\n  count  desc"), nil
			}
			return help("leaf"), nil
		}
		budgets = append(budgets, spec.BudgetSeconds)
		return cleanLoopRun(), nil
	}}
	homes, fixture := homeFixture(t, fake)
	fixture.Preimage = ch.Preimage
	fixture.Preimage["earlier"] = plan.Array{}
	fixture.Preimage["expected"] = nil
	fixture.Subject["runbooks"] = plan.Array{}
	fixture.Subject["subject_file_version"] = "1.5"
	fixture.Subject["commands"] = plan.Array{
		plan.Object{"words": plan.Array{"account"}, "changes_remote": false, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}},
		plan.Object{"words": plan.Array{"count"}, "changes_remote": false, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}},
	}
	for _, command := range []string{"account", "count"} {
		fixture.Keys = append(fixture.Keys, plan.Object{"home": "planted", "words": plan.Array{command}, "runbook": nil, "step": nil, "computation": nil, "offline_args": plan.Array{}, "env": plan.Array{}})
	}
	discovery := discoveryCheck("account", "count")
	discovery.Subject = fixture.Subject
	discovery.Subject["declared_count"] = strictjson.Number("2")
	_, err := Collect(plan.Plan{SubjectDirectory: homes.directory, Checks: []plan.Check{discovery, fixture}}, fake, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(budgets, []int{30, 7}) {
		t.Fatalf("served budgets %v, want [30 7]", budgets)
	}
	ch.Preimage["probe"] = "other"
	if got := invocationBudget(ch, plan.Object{"words": plan.Array{"account"}}); got != nil {
		t.Fatal("non-planted nil budget", got)
	}
	ch.Preimage["budget_seconds"] = strictjson.Number("11")
	for _, probe := range []any{nil, "planted_secret", "other"} {
		ch.Preimage["probe"] = probe
		if got := invocationBudget(ch, plan.Object{"words": plan.Array{"account"}}); got != strictjson.Number("11") {
			t.Fatal(got)
		}
	}
}
