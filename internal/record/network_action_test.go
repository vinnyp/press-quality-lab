package record

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
)

// QE12: network_unverifiable has an action only through its cause.
func TestNetworkActionRequiresCause(t *testing.T) {
	output := Object{"checks": Array{Object{"id": "a", "reason": "network_unverifiable"}}}
	for _, row := range []struct {
		name    string
		context ActionContext
	}{
		{"offline", ActionContext{}},
		{"live", ActionContext{LiveResults: map[string]Resolution{"a": {Result: decide.Result{Reason: "network_unverifiable"}}}}},
		{"live_ignores_offline_cause", ActionContext{InvocationCauses: map[string]Cause{"a": ConfinedKill}, LiveResults: map[string]Resolution{"a": {Result: decide.Result{Reason: "network_unverifiable"}}}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			control := row.context
			if control.LiveResults != nil {
				control.LiveResults = map[string]Resolution{"a": {Result: decide.Result{Reason: "network_unverifiable", Cause: "bypass"}}}
			} else {
				control.InvocationCauses = map[string]Cause{"a": ConfinedKill}
			}
			actions, _, _ := Interim(nil, output, nil, control)
			if len(actions) != 1 || object(actions[0])["action"] == "" {
				t.Fatalf("control: %v", actions)
			}
			defer func() {
				fault, ok := recover().(*Fault)
				if !ok || fault.Rule != "QE12" {
					t.Fatalf("causeless action: got %v, want QE12 internal fault", fault)
				}
			}()
			Interim(nil, output, nil, row.context)
		})
	}
}
