package grade

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU18BehaviourCounts(t *testing.T) {
	for _, row := range []struct {
		name, class string
		status      int
		capture     bool
		want        string
	}{
		{"OwnAnswered401", "answered", 401, false, "auth_and_errors"},
		{"OwnAnswered403", "answered", 403, false, "auth_and_errors"},
		{"Captured401", "answered", 401, true, "response_handling"},
		{"Refused401", "remote-refused", 401, false, "response_handling"},
		{"OwnAnswered404", "answered", 404, false, "response_handling"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{ID: "held", Required: plan.Object{"crediting": true}, Qualifying: true, Behaviour: "response_handling", Preimage: plan.Object{}}
			p := plan.Plan{Checks: []plan.Check{ch, {ID: "unobserved", Qualifying: true, Behaviour: row.want, Preimage: plan.Object{}}, {ID: "noncrediting", Behaviour: row.want, Preimage: plan.Object{}}}}
			inv := observe.Invocation{Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: row.class, Status: row.status}}}}}
			collected := []collect.Check{{Plan: ch}, {Plan: p.Checks[2], Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Class: "answered", Status: 401}}}}}}}}
			if row.capture {
				collected[0].Captures = []observe.Invocation{inv}
			} else {
				collected[0].Invocations = []observe.Invocation{inv}
			}
			output := strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "held", "result": "held_crediting"}, strictjson.Object{"id": "unobserved", "result": "unobserved"}, strictjson.Object{"id": "noncrediting", "result": "held_non_crediting"}}}
			before := string(strictjson.Write(output))
			live := strictjson.Object{"summary": strictjson.Object{}}
			liveJudgeCounts(p, output, live, collected)
			want := strictjson.Array{strictjson.Object{"behaviour": row.want, "qualifying": strictjson.Number("2"), "judged": strictjson.Number("1")}}
			if got := subjectObject(live["summary"])["behaviours"]; !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v want %v", got, want)
			}
			if string(strictjson.Write(output)) != before || p.Checks[0].Behaviour != "response_handling" {
				t.Fatal("reporting changed judge output or plan")
			}
		})
	}
}
