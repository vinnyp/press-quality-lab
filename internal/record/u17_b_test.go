package record

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
)

func TestU17BJudged4xxHasNoRecordAction(t *testing.T) {
	for _, name := range []string{"Held", "Failed"} {
		t.Run(name, func(t *testing.T) {
			outcome := decide.Outcome("held")
			if name == "Failed" {
				outcome = "not_held"
			}
			results := map[string]Resolution{"check": {Result: decide.Result{Outcome: outcome, Unasserted4xx: true}}}
			if got := LiveCauses(results); !reflect.DeepEqual(got, Array{}) {
				t.Fatalf("causes %v", got)
			}
			output := Object{"checks": Array{Object{"id": "check", "result": "held_crediting"}}}
			if name == "Failed" {
				output = Object{"checks": Array{Object{"id": "check", "result": "failed", "failure_kind": "predicate"}}}
			}
			actions, _, _ := Interim(nil, output, NewMasker(nil, nil), ActionContext{LiveResults: results})
			if len(actions) != 0 {
				t.Fatalf("record actions %v", actions)
			}
		})
	}
}
