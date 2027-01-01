package record

import "testing"

// QE13: offline checks cannot carry network reasons.
func TestActionCause(t *testing.T) {
	assertOfflineNetworkRejected(t, ActionContext{})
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
