package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestDiscoveryLevel8RequiresWalk(t *testing.T) {
	// QD2: reaching discovery's rule without running its walk is an engine fault.
	ch := plan.Check{Subject: plan.Object{"declared_count": strictjson.Number("0")}}
	if got := discoveryLevel8(ch, &Discovery{Ran: true}); got != (Result{Level: 8, Outcome: "held"}) {
		t.Fatal(got)
	}
	defer func() {
		if recover() == nil {
			t.Fatal("missing walk did not panic")
		}
	}()
	discoveryLevel8(plan.Check{Subject: plan.Object{"declared_count": strictjson.Number("0")}}, &Discovery{})
}

// QO1 is historical: offline invocation decisions no longer require its marker.
func TestLevel7AcceptsUnconfined(t *testing.T) {
	for _, marker := range []bool{false, true} {
		if got := InvocationOutcome(plan.Check{}, passing(), observe.Run{Markers: observe.Markers{Confinement: marker}}); got != (Result{}) {
			t.Fatal(got)
		}
	}
}
