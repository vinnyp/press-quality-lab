package record

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestLeftOutHasNoEvidenceOrDisplay(t *testing.T) {
	remote := plan.Check{ID: "a-remote", Required: Object{"id": "a-remote", "kind": "plain"}, Preimage: Object{}, Remote: plan.CallMark{LeftOut: true}}
	measured := plan.Check{ID: "z-measured", Required: Object{"id": "z-measured", "kind": "plain"}, Preimage: Object{}}
	doc, display, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{measured, remote}}, Results: map[string]Resolution{measured.ID: {Result: decide.Result{Outcome: "held"}, Expected: "expected", Observed: "observed"}}})
	if err != nil {
		t.Fatal(err)
	}
	req := array(doc["required"])
	if len(req) != 2 || object(req[0])["not_run"] != "remote" {
		t.Fatal(req)
	}
	evidence := array(doc["evidence"])
	if len(evidence) != 1 || object(evidence[0])["check_id"] != measured.ID {
		t.Fatal(evidence)
	}
	if len(display) != 1 || display[measured.ID].Observed != "observed" {
		t.Fatal(display)
	}
	if _, exists := display[remote.ID]; exists {
		t.Fatal("display for left-out check")
	}
}
