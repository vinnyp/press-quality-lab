package livecapture

import (
	"bytes"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRecordedMaskedMethod(t *testing.T) {
	for _, supplied := range []string{"ABCDEFABCDEF", "PLACEDVALUE"} {
		m := livemask.New([]livemask.Credential{{Value: supplied}}, nil)
		s := storeFixture(t, RelayStoreConfig{Masker: m, LeakMasker: livemask.New([]livemask.Credential{{Value: supplied}}, nil)})
		storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
		f := storeExchange(t, 1, "items", "", nil)
		f.Request = round4JSON(t, map[string]any{"method": supplied, "target": "items", "body": nil})
		storeObserve(t, s, f)
		refusal := refusalFixture(t, "one", supplied, "/prefix/segment/items", nil)
		storeObserve(t, s, refusal)
		if err := s.Refusal(refusal, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
			t.Fatal(err)
		}
		r := storeFinalize(t, s)
		if len(r.Exchanges) != 1 || !bytes.Contains(r.Exchanges[0], []byte(`"method":"PQLMASKED"`)) {
			t.Fatalf("method: %s", r.Exchanges)
		}
		if len(r.Refusals) != 1 || !bytes.Contains(r.Refusals[0], []byte(`"method":"PQLMASKED"`)) {
			t.Fatalf("refusal method: %s", r.Refusals)
		}
		if !r.RequestLeak {
			t.Fatal("received method was omitted from key-leak probe")
		}
		if r.Scan() {
			t.Fatal("written method did not scan cleanly")
		}
	}
}
