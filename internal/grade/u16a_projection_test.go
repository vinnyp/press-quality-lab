package grade

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU16aMCPBoundingProjection(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			size := int64(17)
			ch := collect.Check{Plan: plan.Check{Mode: mode, Preimage: plan.Object{"family": "mcp", "probe": "bounding"}}, Result: decide.Result{Outcome: "held", Level: 8, TargetSize: &size}}
			got, err := checkResolution(ch, nil)
			if err != nil || got.TargetSize != int64(17) {
				t.Fatalf("resolution %+v error %v", got, err)
			}
			ch.Result.Outcome = decide.NotObserved
			got, err = checkResolution(ch, nil)
			if err != nil || got.TargetSize != nil {
				t.Fatalf("unobserved resolution %+v error %v", got, err)
			}
		})
	}
}
