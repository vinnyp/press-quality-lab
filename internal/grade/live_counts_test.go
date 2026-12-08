package grade

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveJudgeSummaryCounts(t *testing.T) {
	p := plan.Plan{Checks: []plan.Check{
		{ID: "held", Preimage: plan.Object{"family": "bare"}},
		{ID: "unmeasured", Preimage: plan.Object{"family": "bare"}},
		{ID: "missing", Preimage: plan.Object{"family": "bare"}},
		{ID: "red", Preimage: plan.Object{"family": "determinism"}},
	}}
	output := strictjson.Object{"checks": strictjson.Array{
		strictjson.Object{"id": "held", "result": "held_crediting"},
		strictjson.Object{"id": "unmeasured", "result": "unobserved"},
		strictjson.Object{"id": "red", "result": "not_held"},
	}}
	live := strictjson.Object{"summary": strictjson.Object{}}
	liveJudgeCounts(p, output, live, nil)
	want := strictjson.Object{
		"authored": strictjson.Object{"judged": strictjson.Number("0"), "not_measured": strictjson.Number("0")},
		"families": strictjson.Array{
			strictjson.Object{"family": "bare", "judged": strictjson.Number("1"), "not_measured": strictjson.Number("1")},
			strictjson.Object{"family": "determinism", "judged": strictjson.Number("1"), "not_measured": strictjson.Number("0")},
		},
		"behaviours": strictjson.Array{},
	}
	if !reflect.DeepEqual(live["summary"], want) {
		t.Fatalf("summary %v want %v", live["summary"], want)
	}
}
