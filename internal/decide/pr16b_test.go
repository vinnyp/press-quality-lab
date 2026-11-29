package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestStoreEmptySideContinues(t *testing.T) {
	// QP8: ignoring an empty WAL or journal must still examine a later change.
	yes := true
	empty, nonempty := emptyDigest(), "changed_digest"
	ch := plan.Check{Preimage: plan.Object{"probe": "store_unchanged", "store": "data", "bookkeeping": plan.Array{}}, Keys: []plan.Object{{}}, Seed: []plan.Entry{{Path: "data", Data: []byte("seed")}}}
	for _, side := range []string{"wal", "journal"} {
		t.Run(side, func(t *testing.T) {
			home := observe.HomeChanges{ControlDetected: &yes, Changes: []observe.HomeChange{{Path: "data-" + side, Kind: "file", Change: "created", Digest: &empty}}}
			evidence := Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Details: observe.RunDetails{Home: home}}}}}
			if got := storeUnchanged(ch, evidence); got != (Result{Level: 8, Outcome: "held"}) {
				t.Fatalf("control %+v", got)
			}
			evidence.Invocations[0].Run.Details.Home.Changes = append(home.Changes, observe.HomeChange{Path: "z", Kind: "file", Change: "created", Digest: &nonempty})
			if got := storeUnchanged(ch, evidence); got != (Result{Level: 8, Outcome: "not_held", FailureKind: "predicate"}) {
				t.Fatalf("later change %+v", got)
			}
		})
	}
}
