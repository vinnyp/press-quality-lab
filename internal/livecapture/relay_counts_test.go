package livecapture

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayCountsSurviveUnconfirmed(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "ok", nil)
	f.Attribution = []byte(`{"closed":"completed","masking_unconfirmed":true}`)
	storeObserve(t, s, f)
	// Reuse the suite's schema-valid refusal fixture and callback ordering.
	r := &relaywire.Refusal{Record: round4JSON(t, map[string]any{"invocation": "one", "rule": "QL29", "status": 400, "incomplete": false, "truncated": false, "request": nil})}
	storeObserve(t, s, r)
	if err := s.Refusal(r, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	final := storeFinalize(t, s)
	if !final.MaskingUnconfirmed || len(final.Exchanges) != 0 || len(final.Refusals) != 0 {
		t.Fatalf("unconfirmed lines kept: %+v", final)
	}
	if !reflect.DeepEqual(final.ClassCounts, map[string]uint64{"answered": 1}) || !reflect.DeepEqual(final.RuleCounts, map[string]uint64{"QL29": 1}) {
		t.Fatalf("lost QL5 counts: %v %v", final.ClassCounts, final.RuleCounts)
	}
}
