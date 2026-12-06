package livecapture

import (
	"bytes"
	"encoding/json"
	"testing"
)

func TestRefusalPairsWithObservedFrame(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	a := refusalFixture(t, "A", "GET", "/prefix/alpha", nil)
	b := refusalFixture(t, "B", "GET", "/prefix/beta", nil)
	storeObserve(t, s, a)
	storeObserve(t, s, b)
	keyA := json.RawMessage(`{"marker":"alpha"}`)
	keyB := json.RawMessage(`{"marker":"beta"}`)
	if err := s.Refusal(a, RelayRefusalContext{Key: keyA, TargetPrefix: "/prefix"}); err != nil {
		t.Fatal(err)
	}
	if err := s.Refusal(b, RelayRefusalContext{Key: keyB, TargetPrefix: "/prefix"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if len(r.Refusals) != 2 {
		t.Fatalf("refusals=%d", len(r.Refusals))
	}
	for i, want := range []string{"alpha", "beta"} {
		var row struct {
			Key     struct{ Marker string }
			Request struct{ Target string }
		}
		if err := json.Unmarshal(bytes.TrimSpace(r.Refusals[i]), &row); err != nil {
			t.Fatal(err)
		}
		if row.Key.Marker != want || row.Request.Target != want {
			t.Fatalf("row %d=%s", i, r.Refusals[i])
		}
	}
}
