package livecapture

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strings"
	"testing"
)

func TestNoSetRetainsNoBodies(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{DisableSetBound: true})
	for i := 1; i <= 24; i++ {
		storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: int64(i)})
		storeObserve(t, s, storeExchange(t, int64(i), "items", strings.Repeat("v", 256<<10), nil))
	}
	retained := 0
	for _, f := range s.exchanges {
		retained += len(f.Request) + len(f.Response)
	}
	for _, frame := range s.observed {
		if f, ok := frame.(*relaywire.Exchange); ok {
			retained += len(f.Request) + len(f.Response)
		}
	}
	if retained > 64<<10 {
		t.Fatalf("retained body bytes: %d", retained)
	}
	if s.receivedBytes != 0 {
		t.Fatalf("counted unused serialization: %d", s.receivedBytes)
	}
	r := storeFinalize(t, s)
	if r.ExchangesCount != 24 || r.Unusable {
		t.Fatalf("summary: %+v", r)
	}
}

func TestWildcardBodyStopsAtBound(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, ResponseParts: []string{"/items/*"}})
	values := make([]string, 20000)
	for i := range values {
		values[i] = fmt.Sprintf("supplied-%08d", i)
	}
	body, err := json.Marshal(map[string]any{"items": values})
	if err != nil {
		t.Fatal(err)
	}
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", string(body), nil))
	if count, size := m.ValueTotals(); count != 4096 || size > 256<<10 {
		t.Fatalf("learned count=%d bytes=%d", count, size)
	}
	if m.ScanValuesOutsideText(values[4096], nil) {
		t.Fatal("learned value after bound")
	}
}

func TestNullCrossingAttribution(t *testing.T) {
	for _, attr := range []string{"null", "[]", "42"} {
		t.Run(attr, func(t *testing.T) {
			m := livemask.New(nil, nil)
			s := storeFixture(t, RelayStoreConfig{Masker: m})
			m.LimitLearned(1, 256<<10)
			f := storeExchange(t, 1, "items", "AKIA0000000000000000", nil)
			f.Attribution = json.RawMessage(attr)
			defer func() {
				if r := recover(); r != nil {
					t.Fatalf("attribution panic: %v", r)
				}
			}()
			err := s.Observe(f)
			if attr != "null" && err == nil {
				t.Fatal("non-object attribution accepted")
			}
		})
	}
}

func TestBodyLearningOrder(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, ResponseParts: []string{"/items/*"}})
	m.LimitLearned(2, 256<<10)
	body := `{"earlier":"AKIA0000000000000000","items":["first-declared-value","later-declared-value"]}`
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", body, nil))
	if count, _ := m.ValueTotals(); count != 2 {
		t.Fatalf("body-order count: %d", count)
	}
	if !m.ScanValuesOutsideText("first-declared-value", nil) || m.ScanValuesOutsideText("later-declared-value", nil) {
		t.Fatal("body values learned out of order")
	}
}

func TestNoSetSummaryMatchesRecording(t *testing.T) {
	results := make([]RelayStoreResult, 2)
	for i, noSet := range []bool{false, true} {
		s := storeFixture(t, RelayStoreConfig{DisableSetBound: noSet})
		if !noSet {
			s.AccountFile(0)
		}
		storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
		storeObserve(t, s, storeExchange(t, 1, "items", "supplied response", nil))
		results[i] = storeFinalize(t, s)
	}
	a, b := results[0], results[1]
	if len(a.Exchanges) != 1 || len(b.Exchanges) != 0 || a.ExchangesCount != b.ExchangesCount || a.Unusable != b.Unusable || a.Inputs.Complete != b.Inputs.Complete || a.RequestLeak != b.RequestLeak || a.MaskingUnconfirmed != b.MaskingUnconfirmed {
		t.Fatalf("recording/no-set results: %+v %+v", a, b)
	}
}

func TestCrossingAttributionPreservesNumbers(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	m.LimitLearned(1, 256<<10)
	f := storeExchange(t, 1, "items", "AKIA0000000000000000", nil)
	f.Attribution = json.RawMessage(`{"closed":"completed","extension":{"received":9007199254740993}}`)
	storeObserve(t, s, f)
	if len(s.exchanges) != 1 {
		t.Fatal("crossing exchange missing")
	}
	var attr map[string]json.RawMessage
	if err := json.Unmarshal(s.exchanges[0].Attribution, &attr); err != nil {
		t.Fatal(err)
	}
	if string(attr["extension"]) != `{"received":9007199254740993}` || string(attr["closed"]) != `"bound"` || string(attr["cause"]) != `"recording_bound"` {
		t.Fatalf("crossing attribution: %s", s.exchanges[0].Attribution)
	}
}
