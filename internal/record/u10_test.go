package record

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU10ModeTiers(t *testing.T) {
	// QL2: live and replay claim live, while each target and evidence names its mode.
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		ch := plan.Check{ID: "synthetic-check", Required: Object{}, Preimage: Object{}, Keys: []Object{{"words": Array{"list"}, "offline_args": Array{"--offline"}}}}
		input := Input{Mode: mode, Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{ch.ID: {Result: decide.Result{Outcome: decide.Outcome("held")}}}, Request: "grade", Scope: Array{"conformance"}}
		doc, _, e := Build(input)
		if e != nil {
			t.Fatal(e)
		}
		if doc["claimed_tier"] != "live" {
			t.Fatal(doc["claimed_tier"])
		}
		evidence := array(doc["evidence"])
		if len(evidence) != 1 || object(evidence[0])["tier"] != string(mode) {
			t.Fatal(evidence)
		}
		targets := array(object(evidence[0])["targets"])
		if len(targets) != 1 || object(targets[0])["tier"] != string(mode) {
			t.Fatal(targets)
		}
	}
}

func TestU10LiveStoreArtifact(t *testing.T) {
	// QL3, QL43 and QE8: a null probe still targets the declared store.
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, scripted := range []bool{false, true} {
			ch := plan.Check{ID: "synthetic-check", Required: Object{}, Preimage: Object{"scheme": "pql-check-id-live-1", "family": "store_unchanged", "probe": nil, "store": "data.json"}, Keys: []Object{{"words": Array{"list"}}}}
			doc, _, e := Build(Input{Mode: mode, Scripted: scripted, Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{ch.ID: {Result: decide.Result{Outcome: decide.Outcome("held")}}}, Request: "grade", Scope: Array{"conformance"}})
			if e != nil {
				t.Fatal(e)
			}
			if doc["claimed_tier"] != "live" {
				t.Fatal(doc["claimed_tier"])
			}
			evidence := array(doc["evidence"])
			if len(evidence) != 1 {
				t.Fatal(evidence)
			}
			targets := array(object(evidence[0])["targets"])
			want := Array{Object{"kind": "invocation", "id": "synthetic-check", "tier": string(mode)}, Object{"kind": "artifact", "id": "data.json", "tier": string(mode)}}
			if !reflect.DeepEqual(targets, want) {
				t.Fatal(targets)
			}
		}
	}
}
