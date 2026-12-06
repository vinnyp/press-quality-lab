package livecapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"reflect"
	"strings"
	"testing"
)

func TestRelayStoreDiscardConfirmation(t *testing.T) {
	for _, name := range []string{"attribution", "final_scan", "non_ending_fault"} {
		t.Run(name, func(t *testing.T) {
			m := livemask.New(nil, nil)
			target := "items"
			if name == "final_scan" {
				m.AddValue("qqqq")
				m.AddValue("1Zzz")
				target = "qqqqZzz"
			}
			s := storeFixture(t, RelayStoreConfig{Masker: m})
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			f := storeExchange(t, 1, target, "", nil)
			if name == "attribution" {
				f.Attribution = []byte(`{"closed":"completed","masking_unconfirmed":true}`)
			}
			storeObserve(t, s, f)
			if name == "non_ending_fault" {
				storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "handover"})
			}
			r := storeFinalize(t, s)
			if !r.Unusable || r.Inputs.Complete || (name != "non_ending_fault" && !r.MaskingUnconfirmed) {
				t.Fatalf("discard gate: %+v", r)
			}
			if name != "non_ending_fault" && (len(r.Exchanges) != 0 || len(r.Refusals) != 0) {
				t.Fatal("unconfirmed masking returned publishable lines")
			}
		})
	}
}

func TestRelayStoreRequestScanEvidence(t *testing.T) {
	for _, name := range []string{"body", "exchange_truncated", "exchange_unconfirmed", "response_unconfirmed", "truncated", "request_truncated", "headers_truncated", "masking_unconfirmed", "raw_tail", "planning_failure"} {
		t.Run(name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "pending-secret"}}, nil)})
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			f := storeExchange(t, 1, "items", "", nil)
			wantLeak, wantBound := false, false
			switch name {
			case "body":
				f.Request = round4JSON(t, map[string]any{"method": "POST", "target": "items", "body": []byte("pending-secret")})
				wantLeak = true
			case "exchange_truncated":
				f.Attribution = []byte(`{"closed":"completed","request_truncated":true}`)
				wantBound = true
			case "exchange_unconfirmed":
				f.Attribution = []byte(`{"closed":"completed","masking_unconfirmed":true,"request_masking_unconfirmed":true}`)
				wantBound = true
			case "response_unconfirmed":
				f.Attribution = []byte(`{"closed":"completed","masking_unconfirmed":true,"request_masking_unconfirmed":false}`)
			case "raw_tail":
				f.Attribution = round4JSON(t, map[string]any{"closed": "completed", "raw_headers": []byte("GET / HTTP/1.1\r\nUser-Agent: pending-secret")})
				wantLeak = true
			case "planning_failure":
				f.Request = round4JSON(t, map[string]any{"method": "POST", "target": "items", "body": []byte("pending-secret")})
				storeObserve(t, s, f)
				s.exchanges[0].Timing = []byte(`{`)
				r, err := s.Finalize()
				if err == nil || !r.RequestLeak {
					t.Fatalf("scan lost on planning failure: leak %v err %v", r.RequestLeak, err)
				}
				return
			default:
				storeObserve(t, s, &relaywire.Refusal{Record: round4JSON(t, map[string]any{"invocation": "one", name: true, "request": map[string]any{"method": "GET", "target": "items", "body": []byte{}}})})
				wantBound = true
			}
			if name == "body" || name == "exchange_truncated" || name == "exchange_unconfirmed" || name == "raw_tail" || name == "response_unconfirmed" {
				storeObserve(t, s, f)
			}
			r := storeFinalize(t, s)
			if r.RequestLeak != wantLeak || r.ScanBound != wantBound {
				t.Fatalf("leak %v bound %v; want %v %v", r.RequestLeak, r.ScanBound, wantLeak, wantBound)
			}
		})
	}
}

func TestRelayStoreCrossCredentialLocation(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "placed-secret"}, {Value: "other-secret"}}, nil), Locations: func(id, field, text string) []livemask.ValueSpan {
		if field == "header:x-api-key" {
			return []livemask.ValueSpan{{Start: 0, End: len(text), Values: []string{"placed-secret"}}}
		}
		return nil
	}})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "", nil)
	f.Request = round4JSON(t, map[string]any{"method": "GET", "target": "items", "headers": map[string][]string{"X-Api-Key": {"other-secret"}}})
	storeObserve(t, s, f)
	if !storeFinalize(t, s).RequestLeak {
		t.Fatal("another credential was exempted")
	}
}

func TestRelayStoreFaultInputsMasked(t *testing.T) {
	for _, kind := range []string{"closed", "scoped", "unscoped"} {
		t.Run(kind, func(t *testing.T) {
			m := livemask.New([]livemask.Credential{{Value: "pending-secret"}}, nil)
			s := storeFixture(t, RelayStoreConfig{Masker: m})
			cause := "dial https://upstream.invalid/items?hidden=value pending-secret"
			switch kind {
			case "closed":
				storeObserve(t, s, &relaywire.Closed{Invocation: "one", Error: cause})
			case "scoped":
				storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: cause})
			default:
				storeObserve(t, s, &relaywire.Fault{Cause: cause})
			}
			check := func(in RelayDecisionInputs) {
				t.Helper()
				b := round4JSON(t, in)
				if !bytes.Contains(b, []byte("Cause")) && len(in.InvocationFaults["one"]) == 0 {
					t.Fatal("no cause inspected")
				}
				if bytes.Contains(b, []byte("pending-secret")) || bytes.Contains(b, []byte("hidden=value")) || !bytes.Contains(b, []byte("**************")) {
					t.Fatalf("unsafe fault inputs: %s", b)
				}
			}
			check(s.Inputs())
			check(storeFinalize(t, s).Inputs)
		})
	}
}

func TestRelayStoreCloseFaultProductionOrder(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.Closed{Invocation: "one", Error: "close"})
	s.End(&RelayInvocationFault{Invocation: "one", Cause: "close"})
	in := s.Inputs()
	if !reflect.DeepEqual(in.InvocationFaults["one"], []string{"close"}) || len(in.UnscopedFaults) != 0 || in.Complete {
		t.Fatalf("close scoping %+v", in)
	}
}

func TestRelayStoreNullRefusalEncodingSingleton(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	f := refusalFixture(t, "", "GET", "items", []string{"Accept-Encoding: gzip", "Accept-Encoding: identity"})
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if len(r.Refusals) != 1 {
		t.Fatal(r)
	}
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "pqlheader" {
		t.Fatalf("encoding %+v", got.Request)
	}
}
func TestRelayStoreSchemaCuts(t *testing.T) {
	for _, name := range []string{"control", "long_name", "status_low", "status_high"} {
		t.Run(name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			f := storeExchange(t, 1, "items", "body", nil)
			switch name {
			case "long_name":
				f = storeExchange(t, 1, "items", "body", map[string][]string{strings.Repeat("X", 257): {"v"}})
			case "status_low", "status_high":
				status := 99
				if name == "status_high" {
					status = 600
				}
				f.Response = round4JSON(t, map[string]any{"status": status, "headers": map[string][]string{}, "body": []byte("body"), "body_bytes": 4})
			}
			storeObserve(t, s, f)
			r := storeFinalize(t, s)
			if len(r.Exchanges) != 1 {
				t.Fatal(r)
			}
			cut := name != "control"
			if r.Inputs.ExchangeBounds["one"] != cut || bytes.Contains(r.Exchanges[0], []byte(`"closed":"bound"`)) != cut {
				t.Fatalf("cut %v: %s %+v", cut, r.Exchanges[0], r.Inputs)
			}
		})
	}
}

func TestRelayStoreOpeningOrder(t *testing.T) {
	for _, name := range []string{"reverse_completion", "refusal_first", "several_pending", "missing_open"} {
		t.Run(name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}, Request: livemask.HeaderPolicy{Declared: []string{"X-Secret"}}})
			a := storeExchange(t, 1, "items", "", map[string][]string{"X-Issued": {"first-value"}})
			b := storeExchange(t, 1, "items", "", map[string][]string{"X-Issued": {"second-value"}})
			b.Invocation = "two"
			if err := s.OpenInvocation("two", RelayRefusalContext{Key: refusalKey}); err != nil {
				t.Fatal(err)
			}
			refusal := refusalFixture(t, "one", "GET", "items", []string{"X-Secret: refusal-value"})
			keepRefusal := func() {
				storeObserve(t, s, refusal)
				if err := s.Refusal(refusal, RelayRefusalContext{Key: refusalKey}); err != nil {
					t.Fatal(err)
				}
			}
			if name == "refusal_first" {
				keepRefusal()
			}
			if name != "missing_open" {
				storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
				storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "two", Position: 1})
			}
			if name == "several_pending" {
				keepRefusal()
			}
			storeObserve(t, s, b)
			storeObserve(t, s, a)
			r, err := s.Finalize()
			if name == "missing_open" {
				if err == nil {
					t.Fatal("missing ExchangeOpen accepted")
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			ordinal := "00000001"
			if name == "refusal_first" {
				ordinal = "00000002"
			}
			if len(r.Exchanges) != 2 || !bytes.Contains(r.Exchanges[0], []byte(`"x-issued","pqlmasked`+ordinal+`"`)) {
				t.Fatalf("opening order: %q", r.Exchanges)
			}
			if name == "several_pending" && !bytes.Contains(r.Refusals[0], []byte("pqlmasked00000003")) {
				t.Fatalf("pending opens reordered: %s", r.Refusals[0])
			}
			if name == "refusal_first" && !bytes.Contains(r.Refusals[0], []byte("pqlmasked00000001")) {
				t.Fatal(string(r.Refusals[0]))
			}
		})
	}
}

func TestRelayStoreRecordingBoundPending(t *testing.T) {
	for _, kind := range []string{"file", "fault", "attribution"} {
		t.Run(kind, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			switch kind {
			case "file":
				s.AccountFile(relaySetLimit)
			case "fault":
				storeObserve(t, s, &relaywire.Fault{Cause: "recording_bound"})
			default:
				f := storeExchange(t, 1, "items", "", nil)
				f.Attribution = []byte(`{"closed":"completed","cause":"recording_bound"}`)
				storeObserve(t, s, f)
			}
			storeObserve(t, s, &relaywire.Closed{Invocation: "one"})
			if err := s.OpenInvocation("two", RelayRefusalContext{}); err != nil {
				t.Fatal(err)
			}
			s.AccountFile(1)
			b := round4JSON(t, s.Inputs())
			if !bytes.Contains(b, []byte(`"RecordingBoundInvocations":["one"]`)) || s.Inputs().Complete {
				t.Fatalf("bound lost first pending set: %s", b)
			}
		})
	}
}
func TestRelayStoreAdditionalFaultMappings(t *testing.T) {
	t.Run("generic_end", func(t *testing.T) {
		s := storeFixture(t, RelayStoreConfig{})
		s.End(errors.New("generic"))
		if s.Inputs().Complete {
			t.Fatal("generic end left Complete")
		}
	})
	t.Run("attributed_bound", func(t *testing.T) {
		s := storeFixture(t, RelayStoreConfig{})
		f := storeExchange(t, 1, "items", "", nil)
		f.Attribution = []byte(`{"closed":"completed","cause":"recording_bound"}`)
		storeObserve(t, s, f)
		if !s.Inputs().RecordingBound || s.Inputs().Complete {
			t.Fatal("attributed recording bound missing")
		}
	})
}

func TestRelayStoreValueBoundLocationControls(t *testing.T) {
	for _, field := range []string{"body", "header:x-api-key"} {
		for _, value := range []string{"placed-secret", "other-secret"} {
			t.Run(field+"/"+value, func(t *testing.T) {
				cfg := RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "placed-secret"}, {Value: "other-secret"}}, nil), Locations: func(id, f, text string) []livemask.ValueSpan {
					if f == field {
						return []livemask.ValueSpan{{Start: 0, End: len(text), Values: []string{"placed-secret"}}}
					}
					return nil
				}}
				s := storeFixture(t, cfg)
				storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
				f := storeExchange(t, 1, "items", "", nil)
				req := map[string]any{"method": "POST", "target": "items", "body": []byte{}}
				if field == "body" {
					req["body"] = []byte(value)
				} else {
					req["headers"] = map[string][]string{"X-Api-Key": {value}}
				}
				f.Request = round4JSON(t, req)
				storeObserve(t, s, f)
				if got := storeFinalize(t, s).RequestLeak; got != (value == "other-secret") {
					t.Fatalf("value exemption %s: leak %v", value, got)
				}
			})
		}
	}
}
func TestRelayStoreFaultLateValue(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
	storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "dial late-value"})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, "items", "", map[string][]string{"X-Issued": {"late-value"}}))
	r := storeFinalize(t, s)
	if got := r.Inputs.InvocationFaults["one"]; !reflect.DeepEqual(got, []string{"dial **********"}) {
		t.Fatalf("late cause %q", got)
	}
}

func TestRelayStoreRawScanLines(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		leak      bool
	}{
		{"declared tail", "GET / HTTP/1.1\r\nX-Key: pending-secret", false},
		{"invalid name", "GET / HTTP/1.1\r\nBad Name: pending-secret\r\nAccept: text/plain\r\n\r\n", true},
		{"after header end", "GET / HTTP/1.1\r\nAccept: text/plain\r\n\r\nX-Key: pending-secret\r\n", true},
		{"no colon", "GET / HTTP/1.1\r\npending-secret\r\nAccept: text/plain\r\n\r\n", true},
		{"request remainder", "GET / HTTP/1.1 pending-secret\r\nAccept: text/plain\r\n\r\n", true},
		{"protocol suffix", "GET / HTTP/pending-secret\r\nAccept: text/plain\r\n\r\n", true},
		{"raw method", "pending-secret / HTTP/1.1\r\nAccept: text/plain\r\n\r\n", true},
		{"control", "GET / HTTP/1.1\r\nX-Key: pending-secret\r\n\r\n", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "pending-secret"}}, nil), Locations: func(id, field, text string) []livemask.ValueSpan {
				if field == "header:x-key" {
					return []livemask.ValueSpan{{Start: 0, End: len(text), Values: []string{"pending-secret"}}}
				}
				return nil
			}})
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			f := storeExchange(t, 1, "items", "", nil)
			f.Attribution = round4JSON(t, map[string]any{"closed": "completed", "raw_headers": []byte(row.raw)})
			storeObserve(t, s, f)
			r := storeFinalize(t, s)
			if r.RequestLeak != row.leak {
				t.Fatalf("leak %v want %v", r.RequestLeak, row.leak)
			}
		})
	}
}

func TestRelayStoreQueryDiagnosticQuotes(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: `Get "https://upstream.invalid/items?hidden=value": failed`})
	if got := s.Inputs().InvocationFaults["one"]; !reflect.DeepEqual(got, []string{`Get "https://upstream.invalid/items": failed`}) {
		t.Fatalf("causes %q", got)
	}
}
