package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
	"testing"
)

func TestRefusalTarget(t *testing.T) {
	var keys []Object
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		keys = append(keys, plan.RefusalKey(Array{"delete"}, Array{"delete"}, role, Object{"SYNTHETIC_MODE": "dummy"}))
	}
	ch := plan.Check{ID: "refusal", Required: Object{}, Preimage: Object{"probe": "refusal"}, Keys: keys}
	doc, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{"refusal": {Result: decide.Result{Outcome: "held"}}}})
	if err != nil {
		t.Fatal(err)
	}
	evidence := object(array(doc["evidence"])[0])
	want := Array{Object{"kind": "invocation", "id": "refusal", "tier": "live"}}
	if !reflect.DeepEqual(evidence["targets"], want) || evidence["tier"] != "live" {
		t.Fatalf("evidence %#v", evidence)
	}
}
