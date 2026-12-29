package steering

import "testing"

// The literal digest was independently computed from the LS11 preimage in
// TestConditionComponents. This tests hashing an explicitly supplied 1.0 version;
// it does not assert which version the engine supplies.
func TestConditionTrialRulesDigest(t *testing.T) {
	condition := Condition{Served: "served", Forwarded: []string{"z", "a"}, Model: "model", Text: "find", Acceptable: []string{"a"}, Framing: "frame", DeclaredCount: 16, Rulebook: "1.0", CollectorRevision: 1}
	got, err := condition.Digest()
	if err != nil {
		t.Fatal(err)
	}
	const want = "0549e4757508908d0deed8c6a12dc30836b37209eb0dead3e5cd462dbc2940c5"
	if got != want {
		t.Fatalf("trial condition changed: got %s want %s", got, want)
	}
}
