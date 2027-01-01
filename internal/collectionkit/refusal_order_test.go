package collectionkit

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QT8 keeps the engine-kill branch out of corpus cases. These two raw-fact
// combinations exercise QP21.3>QP21.6 and QP21.4>QP21.6 through Resolve.
func TestRefusalDamageBeforeEngineKill(t *testing.T) {
	for _, store := range []bool{false, true} {
		name := "other"
		if store {
			name = "store"
		}
		t.Run(name, func(t *testing.T) {
			ch := plan.Check{Subject: plan.Object{}, Preimage: plan.Object{
				"probe": "refusal", "earlier": plan.Array{}, "expected": nil,
				"parameters": plan.Object{"text": "confirm", "read_back": plan.Object{}},
			}}
			read := func(text string) *observe.Invocation {
				return &observe.Invocation{Run: observe.Run{Stdout: []byte(text)}}
			}
			yes := true
			facts := &observe.RefusalFacts{
				SeedHasContent: true,
				Unconfirmed: &observe.Invocation{Run: observe.Run{End: observe.End{
					Signal: 9, EngineKilled: true,
				}}},
				UnconfirmedHome: &observe.RefusalComparison{ControlDetected: &yes},
				ReadFirst:       read("before"), ReadLast: read("before"), ReadRepeat: read("before"),
				ReadRefused: read("after"),
			}
			if store {
				facts.UnconfirmedHome.DataPaths = []string{"store"}
			} else {
				facts.UnconfirmedHome.OtherPaths = []string{"other"}
			}
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Refusal: facts, Discovery: &decide.Discovery{}})
			if got.Outcome != "not_held" || got.FailureKind != "predicate" || got.Reason != "" || got.Cause != "" || got.Level != 7 {
				t.Fatalf("damage must decide before engine kill: %+v", got)
			}
		})
	}
}
