package grade

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestRefusalCauseReachesTheNextAction(t *testing.T) {
	// QE24: the grade hands each refusal check's own cause to its next action.
	ch := collect.Check{Plan: plan.Check{ID: "one", Preimage: plan.Object{"probe": "refusal"}}, Result: decide.Result{Outcome: decide.NotObserved, Reason: "input_missing", Cause: "read_back_missing", Level: 7}}
	context := actionContext(Result{}, []collect.Check{ch}, observe.Controls{})
	output := strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "one", "reason": "input_missing"}}}
	actions, _, _ := record.Interim(strictjson.Object{"subject_file_version": "1.3"}, output, record.NewMasker(nil, nil), context)
	if len(actions) != 1 {
		t.Fatalf("actions %#v", actions)
	}
	got, ok := actions[0].(strictjson.Object)
	if !ok || got["cause"] != "read_back_missing" || got["action"] != "The unconfirmed call changed the store's bytes. Declare a read command that shows the data the delete removes." {
		t.Fatalf("action %#v", actions[0])
	}
}
