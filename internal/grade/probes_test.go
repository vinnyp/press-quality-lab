package grade

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
)

func TestProbeActionContext(t *testing.T) {
	checks := []collect.Check{{Plan: plan.Check{ID: "p", Preimage: plan.Object{"probe": "unknown_flag"}}, Result: decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "ordinary_run_failed"}}}
	ctx := actionContext(Result{}, checks, observe.Controls{})
	actions, _, _ := record.Interim(record.Object{"subject_file_version": "1.3"}, record.Object{"checks": record.Array{record.Object{"id": "p", "reason": "precondition_unmet"}}}, record.NewMasker(nil, nil), ctx)
	if len(actions) != 1 {
		t.Fatal(actions)
	}
	action, ok := actions[0].(record.Object)
	if !ok || action["cause"] != "ordinary_run_failed" {
		t.Fatalf("%#v", actions)
	}
}
