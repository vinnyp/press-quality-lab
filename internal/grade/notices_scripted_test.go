//go:build scripted

package grade

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// TestSetupNoticeThroughRun drives a steering run that stops with
// condition_changed, once as a first run and once after a stored list changed.
func TestSetupNoticeThroughRun(t *testing.T) {
	const marker = "Setup succeeded"
	for _, first := range []bool{true, false} {
		o, d := steeringFaultFixture(t)
		var stderr bytes.Buffer
		d.Stderr = &stderr
		_, approval := frontPlan(t, o, d)
		o.PlanOnly, o.Approve = false, approval
		d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
			return &mixedOrderSource{}, func() error { return nil }, nil
		}
		d.Write = func(store.Record) error { return nil }
		d.SteeringRun = func(_ Planned, _ *throwaway.Workspace, _ observe.LiveSource, _ *store.TrialStore, _ string, _ store.Recovery) (record.SteeringInput, error) {
			after, before := strings.Repeat("a", 64), strings.Repeat("b", 64)
			in := record.SteeringInput{Agent: "scripted", Tier: "scripted", Spent: "0", FrozenAfter: &after, Stop: steering.Stop{Kind: "condition_changed"}}
			if !first {
				in.FrozenBefore = &before
			}
			return in, nil
		}
		var out bytes.Buffer
		code, err := Run(o, d, &out)
		if err != nil || code == 70 {
			t.Fatalf("run: %d %v %s", code, err, stderr.String())
		}
		if got := strings.Contains(stderr.String(), marker); got != first {
			t.Fatalf("first=%v notice=%v: %q", first, got, stderr.String())
		}
		if strings.Contains(out.String(), marker) {
			t.Fatal("setup notice reached standard output")
		}
	}
}
