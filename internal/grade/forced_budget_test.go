package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestForcedBudgetPublishedRequest(t *testing.T) {
	checks := []collect.Check{{Plan: plan.Check{ID: "budget"}, Result: decide.Result{Cause: "budget_diverged", CauseExchange: `{"method":"GET","position":3,"ordinal":1,"invocation":{"tool":"read"}}`}}}
	want := strictjson.Array{strictjson.Object{"check_id": "budget", "cause": "budget_diverged", "exchange": `{"method":"GET","position":3,"ordinal":1,"invocation":{"tool":"read"}}`}}
	if got := liveCheckCauses(checks); !reflect.DeepEqual(got, want) {
		t.Fatalf("%v", got)
	}
}
