package record

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
)

// QE12, QE24: assertions below cover the rules named in the proof ledger.
func TestActionCause(t *testing.T) {
	// QE24: an invocation's cause is kept, the gate's cause is not, and a check with none holds null.
	output := Object{"checks": Array{Object{"id": "a", "reason": "network_unverifiable"}, Object{"id": "b", "reason": "could_not_start"}}}
	kill := map[string]Cause{"a": "confined_kill", "b": "confined_kill"}
	for _, row := range []struct {
		name    string
		context ActionContext
		want    any
	}{
		{"invocation", ActionContext{InvocationCauses: kill}, "confined_kill"},
		{"gate", ActionContext{GateCause: "control_failed", InvocationCauses: kill}, nil},
		{"none", ActionContext{}, nil},
		{"live_none", ActionContext{InvocationCauses: kill, LiveResults: map[string]Resolution{"a": {Result: decide.Result{Reason: "network_unverifiable"}}}}, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.name == "none" || row.name == "live_none" {
				defer func() {
					fault, ok := recover().(*Fault)
					if !ok || fault.Rule != "QE12" {
						t.Fatalf("causeless network action: got %v, want QE12 fault", fault)
					}
				}()
				Interim(nil, output, NewMasker(nil, nil), row.context)
				return
			}
			actions, _, _ := Interim(nil, output, NewMasker(nil, nil), row.context)
			if len(actions) != 2 {
				t.Fatal(actions)
			}
			first, second := object(actions[0]), object(actions[1])
			if got, present := first["cause"]; !present || got != row.want {
				t.Fatalf("cause %v present %v want %v", got, present, row.want)
			}
			if got, present := second["cause"]; !present || got != nil {
				t.Fatalf("second cause %v present %v", got, present)
			}
		})
	}
}
