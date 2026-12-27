package decide

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestReplayDependencies(t *testing.T) {
	own := plan.LiveStepKey(nil, "book", "last", 3, plan.Array{"read"})
	early := plan.LiveStepKey(nil, "book", "first", 1, plan.Array{"write"})
	other := plan.LiveStepKey(nil, "other", "first", 1, plan.Array{"write"})
	for _, row := range []struct {
		name            string
		source          plan.Object
		home            string
		compares, reads bool
		want            []string
	}{
		{"judged", own, "home", false, false, []string{"response"}},
		{"earlier_same_home", early, "home", false, false, []string{"response"}},
		{"earlier_other_home", other, "elsewhere", false, false, nil},
		{"compared", early, "elsewhere", true, false, []string{"response"}},
		{"computation", early, "elsewhere", false, true, []string{"response"}},
		{"precondition_computation", early, "elsewhere", false, true, []string{"response"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Keys: []plan.Object{own}, Preimage: plan.Object{"runbook": "book", "step": "last", "parameters": plan.Object{}, "expected": plan.Object{}}}
			if row.compares {
				ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"first", "last"}}}
			}
			if row.reads {
				ch.Preimage["expected"] = plan.Object{"reads": plan.Array{"first"}}
				if row.name == "precondition_computation" {
					ch.Preimage["expected"] = plan.Object{"precondition": plan.Object{"computation": plan.Object{"reads": plan.Array{"first"}}}}
				}
			}
			served := []ReplayInvocation{{Key: row.source, Home: row.home, Exchanges: []ReplayExchange{{Name: "response"}}}, {Key: own, Home: "home"}}
			if reflect.DeepEqual(row.source, own) {
				served = served[:1]
			}
			for _, guard := range []bool{true, false} {
				got := ReplayDependencies(ch, plan.Plan{}, served, guard)
				var names []string
				for _, x := range got {
					names = append(names, x.Name)
				}
				if !reflect.DeepEqual(names, row.want) {
					t.Fatalf("guard=%v got=%v want=%v", guard, names, row.want)
				}
			}
		})
	}
}

func TestReplayDependenciesToolEarlierCalls(t *testing.T) {
	start := plan.ServerStartKey("book", nil, 1)
	earlier := plan.ToolCallKey(start, "get", plan.Object{}, 1)
	own := plan.ToolCallKey(start, "get", plan.Object{}, 2)
	ch := plan.Check{Keys: []plan.Object{own}, Preimage: plan.Object{"runbook": "book", "parameters": plan.Object{}, "expected": plan.Object{}}, Subject: plan.Object{"live": plan.Object{"runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "first", "call": plan.Object{"tool": "get"}}, plan.Object{"name": "last", "call": plan.Object{"tool": "get"}}}}}}}}
	served := []ReplayInvocation{{Key: start, Home: "home", Exchanges: []ReplayExchange{{Name: "start"}}}, {Key: earlier, Home: "home", Exchanges: []ReplayExchange{{Name: "earlier"}}}, {Key: own, Home: "home"}}
	for _, guard := range []bool{true, false} {
		got := ReplayDependencies(ch, plan.Plan{}, served, guard)
		want := []string{"start", "earlier"}
		if guard {
			want = []string{"start"}
		}
		var names []string
		for _, x := range got {
			names = append(names, x.Name)
		}
		if !reflect.DeepEqual(names, want) {
			t.Fatalf("guard=%v got=%v want=%v", guard, names, want)
		}
	}
	ch.Preimage["expected"] = plan.Object{"reads": plan.Array{"first"}}
	if got := ReplayDependencies(ch, plan.Plan{}, served, true); len(got) != 2 {
		t.Fatalf("explicit read: %v", got)
	}
}

// QL52, QL42: a sync check depends on the sync's responses, in request order.
func TestReplayDependenciesSyncAndRequestOrder(t *testing.T) {
	sync := plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)
	list := plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)
	future := plan.ProbeKey("sync", "count", plan.Array{"count"}, 1)
	ch := plan.Check{Keys: []plan.Object{list}}
	served := []ReplayInvocation{
		{Key: observe.Key(sync), Home: "sync-home", Exchanges: []ReplayExchange{{Name: "sync-late", Started: 20}, {Name: "sync-first", Started: 10}}},
		{Key: observe.Key(list), Home: "sync-home", Exchanges: []ReplayExchange{{Name: "list", Started: 30}}},
		{Key: observe.Key(future), Home: "sync-home", Exchanges: []ReplayExchange{{Name: "future", Started: 40}}},
	}
	for _, guard := range []bool{true, false} {
		got := ReplayDependencies(ch, plan.Plan{}, served, guard)
		var names []string
		for _, x := range got {
			names = append(names, x.Name)
		}
		if !reflect.DeepEqual(names, []string{"sync-first", "sync-late", "list"}) {
			t.Fatalf("guard=%v dependencies=%v", guard, names)
		}
	}
}
