package livecapture

import (
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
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
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			storeObserve(t, s, storeExchange(t, 1, "items", string(body), nil))
			if s.Inputs().RecordingBound {
				t.Fatal("bound reached before limit")
			}
			last := fmt.Sprintf("%08d", row.count-1) + suffix
			body, err = json.Marshal([]string{last})
			if err != nil {
				t.Fatal(err)
			}
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 2})
			storeObserve(t, s, storeExchange(t, 2, "items", string(body), nil))
			in := s.Inputs()
			if s.LearnedEnd() == nil {
				t.Fatal("missing learned-bound end")
			}
			if !in.RecordingBound || !in.LearnedBound || in.RelayFault || in.AnyRelayFault || in.Complete {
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
	if m.ScanValuesOutsideText("AKIA"+"0000000000004096", nil) {
		t.Fatal("body shape past bound was learned")
	}
	if count, _ := m.ValueTotals(); count != 4096 {
		t.Fatalf("learned %d body shapes, want 4096", count)
	}
	if got := m.Live("414b4941" + strings.Repeat("30", 12) + "34303935"); got != strings.Repeat("*", 40) {
		t.Fatalf("encoded last shape leaked: %q", got)
	}
	if got := m.Live("AKIA" + "0000000000004096"); got != "********************" {
		t.Fatalf("last shape leaked: %q", got)
	}
}

func TestLearnedBoundOutsideFrame(t *testing.T) {
	for _, source := range []string{"stream", "fault", "report", "closed"} {
		t.Run(source, func(t *testing.T) {
			m := livemask.New(nil, nil)
			s := storeFixture(t, RelayStoreConfig{Masker: m})
			for i := 0; i < 4095; i++ {
				m.AddValue(fmt.Sprintf("value-%08d", i))
			}
			if s.LearnedEnd() != nil {
				t.Fatal("ended before bound")
			}
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 9})
			value := "AKIA" + "0000000000004095"
			switch source {
			case "stream":
				m.Live(value)
			case "fault":
				storeObserve(t, s, &relaywire.Fault{Cause: value})
			case "report":
				storeObserve(t, s, &relaywire.EngineResult{Cause: value})
			case "closed":
				storeObserve(t, s, &relaywire.Closed{Error: value})
			}
			if s.LearnedEnd() == nil {
				t.Fatal("non-frame learning did not end grade")
			}
			in := s.Inputs()
			if !in.RecordingBound || in.Complete || !reflect.DeepEqual(in.RunningAtEnd, []string{"one"}) {
				t.Fatalf("end inputs: %+v", in)
			}
			if len(in.ExchangeBounds) != 0 {
				t.Fatalf("non-frame end cut an exchange: %+v", in)
			}
			count, size := m.ValueTotals()
			late := storeExchange(t, 9, "items", "late-body-value", map[string][]string{"Authorization": {"late-header-value"}})
			var end *LearnedBoundEnd
			if err := s.Observe(late); !errors.As(err, &end) {
				t.Fatalf("late frame: %v", err)
			}
			if n, b := m.ValueTotals(); n != count || b != size {
				t.Fatalf("late frame learned: %d %d", n, b)
			}
			if r := storeFinalize(t, s); len(r.Exchanges) != 0 {
				t.Fatalf("late frame kept: %s", r.Exchanges)
			}
			if got := m.Live(value); got != "********************" {
				t.Fatalf("crossing value unmasked: %q", got)
			}
		})
	}
}

func TestRefusalOnlyLearnedBound(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	for i := 0; i < 4096; i++ {
		f := refusalFixture(t, "one", "GET", "/prefix/segment/items", []string{fmt.Sprintf("Authorization: value-%08d", i)})
		storeObserve(t, s, f)
		if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
			t.Fatal(err)
		}
		if (s.LearnedEnd() != nil) != (i == 4095) {
			t.Fatalf("refusal %d: end=%v", i, s.LearnedEnd())
		}
	}
	in := s.Inputs()
	if !reflect.DeepEqual(in.RunningAtEnd, []string{"one"}) {
		t.Fatalf("running at end: %v", in.RunningAtEnd)
	}
	r := storeFinalize(t, s)
	if r.RefusalsCount != 4096 || len(r.Refusals) != 1000 || !r.Unusable {
		t.Fatalf("refusals: count=%d kept=%d unusable=%v", r.RefusalsCount, len(r.Refusals), r.Unusable)
	}
}

func TestCrossingExchangeHasNoBodies(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
	for i := 0; i < 4095; i++ {
		m.AddValue(fmt.Sprintf("value-%08d", i))
	}
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", "body-must-be-cut", map[string][]string{"X-Issued": {"crossing-value", "past-bound-header"}}))
	r := storeFinalize(t, s)
	if len(r.Exchanges) != 1 {
		t.Fatalf("kept %d exchanges, want crossing exchange", len(r.Exchanges))
	}
	var line struct {
		Closed   string
		Request  struct{ Body any }
		Response struct {
			Body      any
			BodyBytes int `json:"body_bytes"`
		}
	}
	if err := json.Unmarshal(r.Exchanges[0], &line); err != nil {
		t.Fatal(err)
	}
	if line.Closed != "bound" || line.Request.Body != nil || line.Response.Body != nil || line.Response.BodyBytes != 16 {
		t.Fatalf("crossing exchange: %s", r.Exchanges[0])
	}
	if m.Live("past-bound-header") != "*****************" {
		t.Fatal("header past bound not learned")
	}
}

func TestStreamShapeFloodStopsLearningAtBound(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	var body strings.Builder
	for i := 0; i < 20000; i++ {
		fmt.Fprintf(&body, "AKIA%016d ", i)
	}
	got := m.Live(body.String())
	if got != strings.Repeat("******************** ", 20000) {
		t.Fatal("fresh shape past bound leaked")
	}
	if count, _ := m.ValueTotals(); count != 4096 {
		t.Fatalf("stream learned %d values, want 4096", count)
	}
	if s.LearnedEnd() == nil || len(s.Inputs().ExchangeBounds) != 0 {
		t.Fatal("stream flood did not end without an exchange cut")
	}
}

func TestCrossingFrameLearnsHeaderShapesPastBound(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"A-Issued"}, Kept: []string{"Z-Kept"}}})
	for i := 0; i < 4095; i++ {
		m.AddValue(fmt.Sprintf("value-%08d", i))
	}
	storeObserve(t, s, storeExchange(t, 1, "items", "", map[string][]string{"A-Issued": {"crossing-value"}, "Z-Kept": {"AKIA0000000000000001"}}))
	if !m.ScanValuesOutsideText("414b494130303030303030303030303030303031", nil) {
		t.Fatal("header shape past bound not learned whole")
	}
}

func TestWrappedLearnedEndKeepsDistinctInputs(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	for i := 0; i < 4096; i++ {
		m.AddValue(fmt.Sprintf("value-%08d", i))
	}
	s.End(&relaywire.ClientFault{Err: s.LearnedEnd(), Running: []string{"one"}})
	in := s.Inputs()
	if !in.LearnedBound || !in.RecordingBound || in.RelayFault || in.AnyRelayFault || !reflect.DeepEqual(in.RunningAtEnd, []string{"one"}) {
		t.Fatalf("learned end became transport fault: %+v", in)
	}
}

func TestDeclaredResponsePartsStopAtLearnedBound(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, ResponseParts: []string{"/*"}})
	for i := 0; i < 4095; i++ {
		m.AddValue(fmt.Sprintf("value-%08d", i))
	}
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", `["crossing-value","past-bound-part"]`, nil))
	if !s.Inputs().LearnedBound || !m.ScanValuesOutsideText("crossing-value", nil) || m.ScanValuesOutsideText("past-bound-part", nil) {
		t.Fatal("declared response learning crossed bound")
	}
	r := storeFinalize(t, s)
	if len(r.Exchanges) != 1 {
		t.Fatalf("exchanges: %d", len(r.Exchanges))
	}
	var line struct {
		Closed            string
		Request, Response struct{ Body any }
	}
	if err := json.Unmarshal(r.Exchanges[0], &line); err != nil {
		t.Fatal(err)
	}
	if line.Closed != "bound" || line.Request.Body != nil || line.Response.Body != nil {
		t.Fatalf("crossing bodies kept: %s", r.Exchanges[0])
	}
}
