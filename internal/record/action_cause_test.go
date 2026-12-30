package record

import "testing"

// QE13: offline checks cannot carry network reasons, even with an old gate cause.
func TestActionCause(t *testing.T) {
	for cause := range GateActions() {
		assertOfflineNetworkRejected(t, ActionContext{GateCause: Cause(cause)})
	}
	for cause := range InvocationActions() {
		assertOfflineNetworkRejected(t, ActionContext{InvocationCauses: map[string]Cause{"a": Cause(cause)}})
	}
}

func assertOfflineNetworkRejected(t *testing.T, context ActionContext) {
	t.Helper()
	for _, reason := range []string{"network_unverifiable", "network_attempted"} {
		func() {
			defer func() {
				f, ok := recover().(*Fault)
				if !ok || f.Rule != "QE13" {
					t.Fatalf("%s: got %v, want QE13 fault", reason, f)
				}
			}()
			Interim(nil, Object{"checks": Array{Object{"id": "a", "reason": reason}}}, NewMasker(nil, nil), context)
		}()
	}
}
