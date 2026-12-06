package grade

import (
	"bytes"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aAnsweredNoteScorecard(t *testing.T) {
	ch := collect.Check{Plan: plan.Check{ID: "check", Mode: plan.LiveMode, Preimage: plan.Object{"predicate": "stdout_equals", "family": nil}}, Result: decide.Result{Outcome: "held", Unasserted4xx: true}}
	r, err := checkResolution(ch, record.NewMasker(nil, nil))
	if err != nil {
		t.Fatal(err)
	}
	observed, ok := r.Observed.(strictjson.Object)
	if !ok {
		t.Fatalf("observed %T", r.Observed)
	}
	if observed["unasserted_4xx"] != true {
		t.Fatalf("observed %v", observed)
	}
	doc := strictjson.Object{"mode": "live", "live": strictjson.Object{}, "judge_input": strictjson.Object{"required": strictjson.Array{strictjson.Object{"id": "check", "dimension": "execution"}}, "evidence": strictjson.Array{strictjson.Object{"check_id": "check", "observed": observed}}}, "judge_output": strictjson.Object{"checks": strictjson.Array{strictjson.Object{"id": "check", "result": "held_crediting"}}, "dimensions": strictjson.Array{strictjson.Object{"dimension": "execution", "state": "measured"}}}}
	var out bytes.Buffer
	if err := scorecard.Render(&out, doc, nil, func(s string) string { return s }, nil); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(out.String(), "check check: held_crediting\n  next action: An answered 4xx ended a request this step sent, and no request assertion of the step compares that request or one before it, so the check was judged. If the API's data differs from what the check expects, add a request assertion that pins that request (QL46), or, for the sync's run, pin its `requests` (QL52); for any other generated probe, check its declared live arguments.") {
		t.Fatal(out.String())
	}
}
