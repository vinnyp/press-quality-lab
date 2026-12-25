package grade

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
)

func TestHintContradictionAction(t *testing.T) {
	// QL66: the scorecard names both causes beside a red hint check, and beside no other check.
	for _, row := range []struct {
		name, probe string
		outcome     decide.Outcome
		want        bool
	}{
		{"red", "hints", "not_held", true}, {"held", "hints", "held", false}, {"not_observed", "hints", decide.NotObserved, false}, {"listing_red", "listing", "not_held", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			display := record.EvidenceCopy{}
			ch := plan.Check{ID: "one", Mode: plan.LiveMode, Preimage: plan.Object{"family": "mcp", "probe": row.probe}}
			addScorecardDetails(display, []collect.Check{{Plan: ch, Result: decide.Result{Outcome: row.outcome}}}, record.NewMasker(nil, nil))
			got := strings.Join(display["one"].Scorecard, "\n")
			if has := strings.Contains(got, "readOnlyHint") && strings.Contains(got, "must_not_run"); has != row.want {
				t.Fatalf("lines %q want %v", got, row.want)
			}
		})
	}
}
