package livecapture

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestLearnedValueBound(t *testing.T) {
	for _, row := range []struct {
		name         string
		count, width int
	}{
		{"distinct", 4096, 16}, {"bytes", 1024, 256}, {"UTF-8 bytes", 1024, 256},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := livemask.New([]livemask.Credential{{Value: "placed-value"}}, []string{strings.Repeat("e", 512)})
			s := storeFixture(t, RelayStoreConfig{Masker: m, ResponseParts: []string{"/*"}})
			// The held twin leaves exactly one value and one value-width below the bound.
			suffix := strings.Repeat("v", row.width-8)
			if row.name == "UTF-8 bytes" {
				suffix = strings.Repeat("é", 124)
			}
			values := make([]string, row.count-1)
			for i := range values {
				values[i] = fmt.Sprintf("%08d", i) + suffix
			}
			body, err := json.Marshal(values)
			if err != nil {
				t.Fatal(err)
			}
			storeObserve(t, s, storeExchange(t, 1, "items", string(body), nil))
			if s.Inputs().RecordingBound {
				t.Fatal("bound reached before limit")
			}
			last := fmt.Sprintf("%08d", row.count-1) + suffix
			body, err = json.Marshal([]string{last})
			if err != nil {
				t.Fatal(err)
			}
			storeObserve(t, s, storeExchange(t, 2, "items", string(body), nil))
			in := s.Inputs()
			if s.LearnedEnd() == nil {
				t.Fatal("missing learned-bound end")
			}
			if !in.RecordingBound || !in.RelayFault || !in.AnyRelayFault || in.Complete {
				t.Fatalf("bound did not end grade: %+v", in)
			}
			for _, v := range []string{last} {
				if m.Live(v) == v {
					t.Fatal("crossing frame not learned whole")
				}
			}
			result := storeFinalize(t, s)
			if !result.Unusable || result.Inputs.Complete {
				t.Fatal("bounded recording usable")
			}
		})
	}
}

func TestManyShapesLearnedTogether(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	var b strings.Builder
	for i := 0; i < 4097; i++ {
		fmt.Fprintf(&b, "AKIA%016d ", i)
	}
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", b.String(), nil))
	if !s.Inputs().RecordingBound {
		t.Fatal("shape discoveries did not reach bound")
	}
	// A raw shape echo would discover itself and hide incomplete frame learning.
	if !m.ScanValuesOutsideText("AKIA"+"0000000000004096", nil) {
		t.Fatal("crossing frame's last value was not learned")
	}
	if got := m.Live("414b4941" + strings.Repeat("30", 12) + "34303936"); got != strings.Repeat("*", 40) {
		t.Fatalf("encoded last shape leaked: %q", got)
	}
	if got := m.Live("AKIA" + "0000000000004096"); got != "********************" {
		t.Fatalf("last shape leaked: %q", got)
	}
}
