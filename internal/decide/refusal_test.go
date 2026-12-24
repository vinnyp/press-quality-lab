package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestRefusalUnimplementedOutcome(t *testing.T) {
	defer func() {
		v := recover()
		fault, ok := v.(*plan.Fault)
		if !ok || fault.Rule != "QP21" {
			t.Fatalf("panic %#v", v)
		}
	}()
	level7(plan.Check{Preimage: plan.Object{"probe": "refusal"}}, observe.Controls{}, Evidence{})
}

func TestRefusalReadBackPlaceholder(t *testing.T) {
	for _, field := range []string{"class", "writes"} {
		t.Run(field, func(t *testing.T) {
			read := plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false}
			s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"delete"}, "class": "destructive", "writes": true}, read}, "runbooks": plan.Array{}}
			ch := plan.Check{Subject: s, Scopes: []rulebook.Scope{rulebook.DestructiveScope}, Preimage: plan.Object{"probe": "refusal", "words": plan.Array{"delete"}, "parameters": plan.Object{"read_back": plan.Object{"words": plan.Array{"list"}}}}}
			if got := level2(ch, observe.Controls{}, Evidence{}); got.Level != 0 {
				t.Fatalf("control %+v", got)
			}
			read[field] = plan.Object{"placeholder": "fill this"}
			if got := level2(ch, observe.Controls{}, Evidence{}); got.Level != 2 || got.Reason != "placeholder_unfilled" {
				t.Fatalf("blocked %+v", got)
			}
		})
	}
}
