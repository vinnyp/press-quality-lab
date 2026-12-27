package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"reflect"
	"testing"
)

// QE24: assertions below cover the rules named in the proof ledger.
// QL40: row causes keep their reasons and mode-specific next actions.
func TestRowsActions(t *testing.T) {
	for _, live := range []bool{false, true} {
		for _, r := range []struct{ cause, reason, action string }{
			{"rows_cut", "harness_fault", "The output passed the bytes the engine keeps. Declare arguments that return less."},
			{"rows_unreadable", "precondition_unmet", "Check the declared format and pointer against the output, and for a tool that the declared text item exists."},
			{"zero_rows", "empty_target", "Seed data the command returns, or declare why its rows may be empty."},
		} {
			name := "offline_"
			if live {
				name = "live_"
			}
			t.Run(name+r.cause, func(t *testing.T) {
				action := r.action
				if live && r.cause == "zero_rows" {
					action = "Grade against an account whose data the command returns, or declare why its rows may be empty."
				}
				resolution := Resolution{Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(r.reason), Cause: r.cause}}
				context := ActionContext{RowResults: map[string]Resolution{"check": resolution}}
				if live {
					context.LiveResults = map[string]Resolution{"check": resolution}
				}
				got, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "check", "reason": r.reason}}}, nil, context)
				want := Array{Object{"check_id": "check", "dimension": nil, "reason": r.reason, "cause": r.cause, "action": action}}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("got %#v want %#v", got, want)
				}
			})
		}
	}
}
