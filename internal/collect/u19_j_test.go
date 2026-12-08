package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestU19SharedStoreControl(t *testing.T) {
	for _, name := range []string{"ByteBound", "Runbook"} {
		t.Run(name, func(t *testing.T) {
			runs, controls := 0, 0
			f := &homeFake{run: func(_ observe.Key, spec observe.Spec) (observe.Run, error) {
				runs++
				return observe.Run{Details: observe.RunDetails{Home: observe.HomeChanges{ControlDetected: spec.StoreControl}}}, nil
			}}
			s, ch := homeFixture(t, f)
			ch.Mode = plan.LiveMode
			ch.Subject["live"] = plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "remote_effect": "writes", "remote_safe": "once"}}}
			ch.Preimage = plan.Object{"family": "byte_bound", "invocation": plan.Object{"words": plan.Array{}}}
			k := observe.Key(plan.ProbeKey("byte_bound", nil, plan.Array{}, 1))
			if name == "Runbook" {
				ch.Preimage = plan.Object{"runbook": "book", "step": "writer", "invocation": plan.Object{"words": plan.Array{}}}
				k = observe.Key{"kind": "step", "runbook": "book", "step": "writer", "words": plan.Array{}}
			}
			s.checks[ch.ID] = ch
			store := ch
			store.ID = "store"
			store.Preimage = plan.Object{"family": "store_unchanged", "invocation": plan.Object{"words": plan.Array{}}}
			s.checks[store.ID] = store
			compare := s.preparation.compare
			s.preparation.compare = func(a, b throwaway.HomeSnapshot) ([]throwaway.HomeDelta, bool) {
				controls++
				return compare(a, b)
			}
			first, err := s.Observe(k, observe.Spec{CheckID: ch.ID})
			if err != nil || first.Details.Home.ControlDetected != nil {
				t.Fatalf("first control %v err %v", first.Details.Home.ControlDetected, err)
			}
			for range 2 {
				r, err := s.Observe(k, observe.Spec{CheckID: store.ID})
				if err != nil || r.Details.Home.ControlDetected == nil || !*r.Details.Home.ControlDetected {
					t.Fatalf("store control %v err %v", r.Details.Home.ControlDetected, err)
				}
			}
			if runs != 1 || controls != 1 {
				t.Fatalf("runs %d controls %d want one each", runs, controls)
			}
		})
	}
}
