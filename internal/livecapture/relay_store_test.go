package livecapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func storeFixture(t *testing.T, cfg RelayStoreConfig) *RelayStore {
	t.Helper()
	if cfg.Masker == nil {
		cfg.Masker = livemask.New(nil, nil)
	}
	s, err := NewRelayStore(cfg)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.OpenInvocation("one", RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	return s
}
func storeExchange(t *testing.T, n int64, target, body string, responseHeaders map[string][]string) *relaywire.Exchange {
	t.Helper()
	return &relaywire.Exchange{Invocation: "one", Position: n, Class: "answered", Request: round4JSON(t, map[string]any{"method": "GET", "target": target, "headers": map[string][]string{}, "body": []byte{}}), Response: round4JSON(t, map[string]any{"status": 200, "headers": responseHeaders, "body": []byte(body), "body_bytes": len(body)}), Attribution: json.RawMessage(`{"closed":"completed","credentials":[]}`), Timing: round4JSON(t, map[string]int64{"start": n * 1000000, "end": n*1000000 + 1})}
}
func storeObserve(t *testing.T, s *RelayStore, f relaywire.Frame) {
	t.Helper()
	if err := s.Observe(f); err != nil {
		t.Fatal(err)
	}
}
func storeFinalize(t *testing.T, s *RelayStore) RelayStoreResult {
	t.Helper()
	r, err := s.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	return r
}
func TestRelayStoreLateValueAndOrder(t *testing.T) {
	cfg := RelayStoreConfig{Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}}
	s := storeFixture(t, cfg)
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 2})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 5})
	// Completion/pipe order is deliberately 5, 2, 1. Occurrence order is 1, 2, 5.
	storeObserve(t, s, storeExchange(t, 5, "five", "", map[string][]string{"X-Issued": {"late-value"}}))
	storeObserve(t, s, storeExchange(t, 2, "two/late-value", "late-value", nil))
	storeObserve(t, s, storeExchange(t, 1, "first", "", map[string][]string{"X-Issued": {"first-value"}}))
	r := storeFinalize(t, s)
	if len(r.Exchanges) != 3 || r.ExchangesCount != 3 || len(r.Observed) != 6 || r.Unusable {
		t.Fatalf("%+v", r)
	}
	for i, want := range []string{`"x-issued","pqlmasked00000001"`, `"target":"two/pqlmasked00000002"`, `"x-issued","pqlmasked00000002"`} {
		if !bytes.Contains(r.Exchanges[i], []byte(want)) {
			t.Fatalf("line %d: %s", i, r.Exchanges[i])
		}
	}
	if !bytes.Contains(r.Exchanges[1], []byte(`"body":"pqlmasked00000002"`)) {
		t.Fatal(string(r.Exchanges[1]))
	}
	if !bytes.Contains(storeFrame(t, r.Observed[3]).Response, []byte("late-value")) {
		t.Fatal("raw evidence lost")
	}
}
func TestRelayStoreHeaderOrderAndBounds(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{Response: livemask.HeaderPolicy{ResponseCredentials: []string{"A-Issued", "Z-Issued"}}})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "ok", map[string][]string{"Z-Issued": {"z1", "z2"}, "A-Issued": {"first-header-value"}})
	f.Attribution = round4JSON(t, map[string]any{"closed": "completed", "raw_headers": []byte("GET / HTTP/1.1\r\nUser-Agent: second\r\nAccept: first\r\n\r\n")})
	storeObserve(t, s, f)
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte(`"headers":[["a-issued","pqlmasked00000001"],["z-issued","pqlmasked00000002"],["z-issued","pqlmasked00000003"]]`)) {
		t.Fatal(string(r.Exchanges[0]))
	}
	if !bytes.Contains(r.Exchanges[0], []byte(`"headers":[["User-Agent","second"],["Accept","first"]]`)) {
		t.Fatal(string(r.Exchanges[0]))
	}
}
func TestRelayStoreSetBound(t *testing.T) {
	for _, n := range []uint64{(1 << 30) - 1, 1 << 30, (1 << 30) + 1, ^uint64(0)} {
		s := storeFixture(t, RelayStoreConfig{})
		s.AccountFile(n)
		in := s.Inputs()
		if in.RecordingBound != (n >= 1<<30) || in.Complete != (n < 1<<30) {
			t.Fatal(n, in)
		}
	}
	split := storeFixture(t, RelayStoreConfig{})
	split.AccountFile((1 << 30) - 2)
	split.AccountFile(1)
	if split.Inputs().RecordingBound {
		t.Fatal("split count below bound")
	}
	split.AccountFile(1)
	if !split.Inputs().RecordingBound {
		t.Fatal("split count at bound")
	}

	// Real exchange serialization counts too, even without a disk writer.
	s := storeFixture(t, RelayStoreConfig{})
	s.AccountFile((1 << 30) - 10)
	storeObserve(t, s, storeExchange(t, 1, "items", "ok", nil))
	if !s.Inputs().RecordingBound {
		t.Fatal("exchange bytes not counted")
	}
}
func TestRelayStoreRefusalBounds(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	hugeKey := json.RawMessage(`{"kind":"probe","family":"bare","probe":null,"words":["` + strings.Repeat("x", 70000) + `"],"occurrence":1}`)
	for i := 0; i < 1002; i++ {
		f := refusalFixture(t, "one", "GET", "/prefix/segment/items", nil)
		context := RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}
		if i == 0 {
			context.Key = hugeKey
		}
		storeObserve(t, s, f)
		if err := s.Refusal(f, context); err != nil {
			t.Fatal(err)
		}
	}
	r := storeFinalize(t, s)
	if r.RefusalsCount != 1002 || r.RefusalsNotKept != 2 || len(r.Refusals) != 1000 || r.ReceivedBytes != 0 || r.Inputs.RecordingBound {
		t.Fatalf("counts %d/%d/%d bytes %d", r.RefusalsCount, r.RefusalsNotKept, len(r.Refusals), r.ReceivedBytes)
	}
	for _, line := range r.Refusals {
		if len(line) > 65536 {
			t.Fatal(len(line))
		}
		assertRefusalSchema(t, line)
	}
}
func TestRelayStoreRefusalLineAndDigest(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{Masker: livemask.New([]livemask.Credential{{Value: "test-secret"}}, nil)})
	f := refusalFixture(t, "one", "GET", "/prefix/segment/"+strings.Repeat("x", 64000)+"test-secret", []string{"Accept: " + strings.Repeat("a", 4000)})
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if len(r.Refusals) != 1 || len(r.Refusals[0]) > 65536 {
		t.Fatal("line bound")
	}
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
		t.Fatal(err)
	}
	if !got.Request.HeadersTruncated || len(got.Request.Headers) != 0 || got.Request.Digest == "" {
		t.Fatalf("%+v", got.Request)
	}
	if got.Request.Target == nil || !strings.HasSuffix(*got.Request.Target, "pqlmasked00000001") {
		t.Fatal("target dropped before headers")
	}
}
func TestRelayStoreAllFaultMappings(t *testing.T) {
	for _, row := range []struct {
		name string
		run  func(*RelayStore)
		want RelayDecisionInputs
	}{
		{"relay_end", func(s *RelayStore) { s.End(&RelayFault{Running: []string{"one"}, Err: errors.New("pipe")}) }, RelayDecisionInputs{RelayFault: true, AnyRelayFault: true, RunningAtEnd: []string{"one"}, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}},
		{"caller_end", func(s *RelayStore) { s.End(&RelayEnd{Err: errors.New("caller")}) }, RelayDecisionInputs{CallerEnd: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}},
		{"scoped", func(s *RelayStore) { storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "handover"}) }, RelayDecisionInputs{AnyRelayFault: true, InvocationFaults: map[string][]string{"one": {"handover"}}, ExchangeBounds: map[string]bool{}}},
		{"after_ack", func(s *RelayStore) {
			storeObserve(t, s, &relaywire.Closed{Invocation: "one"})
			storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "handover"})
		}, RelayDecisionInputs{AnyRelayFault: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}},
		{"unscoped", func(s *RelayStore) { storeObserve(t, s, &relaywire.Fault{Cause: "handover"}) }, RelayDecisionInputs{AnyRelayFault: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}, UnscopedFaults: []RelayTimedFault{{Cause: "handover", Invocations: []string{"one"}}}}},
		{"invocation_end", func(s *RelayStore) {
			storeObserve(t, s, &relaywire.Closed{Invocation: "one", Error: "close"})
			s.End(&RelayInvocationFault{Invocation: "one", Cause: "close"})
		}, RelayDecisionInputs{AnyRelayFault: true, InvocationFaults: map[string][]string{"one": {"close"}}, ExchangeBounds: map[string]bool{}}},
		{"recording_bound", func(s *RelayStore) { storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "recording_bound"}) }, RelayDecisionInputs{RecordingBound: true, RecordingBoundInvocations: []string{"one"}, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}},
		{"exchange_bound", func(s *RelayStore) { storeObserve(t, s, &relaywire.Fault{Invocation: "one", Cause: "exchange_bound"}) }, RelayDecisionInputs{Complete: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{"one": true}}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			row.run(s)
			if got := s.Inputs(); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %+v want %+v", got, row.want)
			}
		})
	}
}
func TestRelayStoreObservedLeak(t *testing.T) {
	for _, inside := range []bool{false, true} {
		t.Run(fmt.Sprint(inside), func(t *testing.T) {
			cfg := RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "long-secret"}}, nil)}
			if inside {
				cfg.Locations = func(id, field, text string) []livemask.ValueSpan {
					if field == "target" {
						return []livemask.ValueSpan{{Start: 0, End: len(text), Values: []string{"long-secret"}}}
					}
					return nil
				}
			}
			s := storeFixture(t, cfg)
			f := refusalFixture(t, "", "GET", "long-secret", nil)
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			if r.RequestLeak == inside || r.ScanBound {
				t.Fatalf("leak %v bound %v", r.RequestLeak, r.ScanBound)
			}
		})
	}
}
func TestRelayStoreRawCopiesAndFinalBarrier(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "ok", nil)
	storeObserve(t, s, f)
	f.Request[0] = '!'
	r := storeFinalize(t, s)
	if !json.Valid(storeFrame(t, r.Observed[1]).Request) || len(r.Exchanges) != 1 {
		t.Fatal("raw alias")
	}
	if _, err := s.Finalize(); err == nil {
		t.Fatal("second final pass accepted")
	}
	if err := s.Observe(storeExchange(t, 2, "items", "ok", nil)); err == nil {
		t.Fatal("post-final collection accepted")
	}
}

func TestRelayStoreMaskedFieldFallback(t *testing.T) {
	m := livemask.New(nil, nil)
	m.AddValue("q")
	s := storeFixture(t, RelayStoreConfig{Masker: m, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"Z-Credential"}}})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	name := strings.Repeat("X", 245) + "q"
	f := storeExchange(t, 1, "items", "", map[string][]string{name: {"unkept"}, "Z-Credential": {"other-value"}})
	storeObserve(t, s, f)
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte(`["pqlheader","pqlheader"]`)) || !bytes.Contains(r.Exchanges[0], []byte(`["z-credential","pqlmasked00000001"]`)) {
		t.Fatal(string(r.Exchanges[0]))
	}
	if r.Unusable || !r.Inputs.Complete {
		t.Fatal("placeholder made set unusable")
	}
}
func TestRelayStoreNullTargetDigestOrdinal(t *testing.T) {
	m := livemask.New(nil, nil)
	m.AddValue("digested-value")
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	f := refusalFixture(t, "", "GET", "/digested-value", nil)
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	// SHA-256 of /pqlmasked00000001, independent of the production digest.
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Target != nil || got.Request.Digest != "ccb52cf32d4fa3583bbc23a029a0438a297954e6a51b62bc586442416c8d5e2c" {
		t.Fatalf("%+v", got.Request)
	}
}
func TestRelayStoreResponseCutInput(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	headers := map[string][]string{}
	for i := 0; i < 257; i++ {
		headers[fmt.Sprintf("X-%03d", i)] = []string{"v"}
	}
	storeObserve(t, s, storeExchange(t, 1, "items", "must-not-keep-body", headers))
	if !s.Inputs().ExchangeBounds["one"] {
		t.Fatal("received response cut was not exposed at its barrier")
	}
	r := storeFinalize(t, s)
	if !r.Inputs.ExchangeBounds["one"] || !bytes.Contains(r.Exchanges[0], []byte(`"closed":"bound"`)) || !bytes.Contains(r.Exchanges[0], []byte(`"body_bytes":18`)) || bytes.Contains(r.Exchanges[0], []byte("must-not-keep-body")) {
		t.Fatal(string(r.Exchanges[0]), r.Inputs)
	}
}
func TestRelayStoreFinalSizeDoesNotChangeDecisions(t *testing.T) {
	m := livemask.New(nil, nil)
	m.AddValue("q")
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "q", "", nil)
	raw, err := rawRelayExchangeLine(f, RelayRefusalContext{Key: refusalKey}, s.config)
	if err != nil {
		t.Fatal(err)
	}
	s.AccountFile((1 << 30) - uint64(len(raw)) - 1)
	storeObserve(t, s, f)
	if s.Inputs().RecordingBound {
		t.Fatal("raw set was within bound")
	}
	r := storeFinalize(t, s)
	if !r.Unusable || r.Inputs.Complete || r.Inputs.RecordingBound || r.MaskedBytes <= 1<<30 {
		t.Fatalf("%+v", r)
	}
}

func TestRelayStoreTargetFallbackIsFinalOnly(t *testing.T) {
	m := livemask.New(nil, nil)
	m.AddValue("q")
	s := storeFixture(t, RelayStoreConfig{Masker: m})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, storeExchange(t, 1, strings.Repeat("x", 65000)+strings.Repeat("q-", 40), "body", nil))
	if s.Inputs().ExchangeBounds["one"] {
		t.Fatal("raw target fits")
	}
	r := storeFinalize(t, s)
	if !r.FinalExchangeBounds["one"] || r.Inputs.ExchangeBounds["one"] || !bytes.Contains(r.Exchanges[0], []byte(`"target":"pqlheader"`)) || !bytes.Contains(r.Exchanges[0], []byte(`"closed":"bound"`)) || !bytes.Contains(r.Exchanges[0], []byte(`"body_bytes":4`)) {
		t.Fatalf("%s %+v", r.Exchanges[0], r)
	}
}
func TestRelayStoreFinalUnreadableHeaders(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.Final{UnreadableHeaders: 1})
	if r := storeFinalize(t, s); !r.ScanBound {
		t.Fatal("unreadable request was scanned as complete")
	}
}

func storeFrame(t *testing.T, f relaywire.Frame) *relaywire.Exchange {
	t.Helper()
	e, ok := f.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("unexpected frame %T", f)
	}
	return e
}

func TestRelayStoreInterleavesRefusalsByOpening(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := refusalFixture(t, "one", "GET", "/prefix/segment/refused", []string{"Authorization: refusal-value"})
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	storeObserve(t, s, storeExchange(t, 1, "items", "", map[string][]string{"X-Issued": {"exchange-value"}}))
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte(`["x-issued","pqlmasked00000001"]`)) || !bytes.Contains(r.Refusals[0], []byte(`["Authorization","pqlmasked00000002"]`)) {
		t.Fatalf("%s %s", r.Exchanges[0], r.Refusals[0])
	}
}
func TestRelayStoreRefusalEncodingUsesReceivedHeaders(t *testing.T) {
	for _, terminated := range []bool{false, true} {
		t.Run(fmt.Sprint(terminated), func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			raw := "GET /prefix/segment/items HTTP/1.1\r\nAccept: kept\r\n"
			if terminated {
				raw += "\r\n"
			}
			f := &relaywire.Refusal{Record: round4JSON(t, map[string]any{"invocation": "one", "rule": "QL34", "incomplete": true, "truncated": true, "raw_headers": []byte(raw), "request": map[string]any{"method": "GET", "target": "/prefix/segment/items", "body": []byte{}, "accept_encoding": []string{"wrong"}}})}
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			var got struct{ Request relayRefusalRequest }
			if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
				t.Fatal(err)
			}
			if terminated {
				if got.Request.HeadersTruncated || got.Request.Encoding.Original != nil {
					t.Fatalf("%+v", got)
				}
			} else {
				if !got.Request.HeadersTruncated || got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "pqlheader" {
					t.Fatalf("%+v", got)
				}
			}
		})
	}
	s := storeFixture(t, RelayStoreConfig{})
	f := refusalFixture(t, "one", "GET", "/prefix/segment/items", []string{"Accept-Encoding: gzip", "Accept-Encoding: identity"})
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Refusals[0], []byte(`"original":"gzip, identity"`)) {
		t.Fatal(string(r.Refusals[0]))
	}
}

func TestRelayStoreRefusalSchemaReduction(t *testing.T) {
	for _, row := range []struct {
		name, method string
		headers      []string
		requestNull  bool
		headerCount  int
		truncated    bool
	}{
		{"control", "GET", []string{"Accept: kept"}, false, 1, false},
		{"method", "get", []string{"Accept: kept"}, true, 0, false},
		{"received_name", "GET", []string{strings.Repeat("X", 257) + ": value", "Accept: kept"}, false, 1, true},
		{"count", "GET", strings.Split(strings.Repeat("Accept: kept\n", 256)+"Accept: dropped", "\n"), false, 256, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			f := refusalFixture(t, "one", row.method, "/prefix/segment/items", row.headers)
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			var got struct{ Request *relayRefusalRequest }
			if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
				t.Fatal(err)
			}
			if (got.Request == nil) != row.requestNull {
				t.Fatal(string(r.Refusals[0]))
			}
			if got.Request != nil && (len(got.Request.Headers) != row.headerCount || got.Request.HeadersTruncated != row.truncated) {
				t.Fatal(string(r.Refusals[0]))
			}
		})
	}
}
func TestRelayStoreContextOwnedAndFirstWins(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	storeObserve(t, s, &relaywire.Closed{Invocation: "one"})
	replacement := []byte(`{"kind":"enumeration","when":"before","page":1}`)
	if err := s.OpenInvocation("one", RelayRefusalContext{Key: replacement}); err != nil {
		t.Fatal(err)
	}
	replacement[0] = '!'
	storeObserve(t, s, storeExchange(t, 1, "items", "ok", nil))
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte(`"key":{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)) {
		t.Fatal(string(r.Exchanges[0]))
	}
}

func TestRelayStoreLearnsBeforeFinalPass(t *testing.T) {
	m := livemask.New(nil, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 2})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 5})
	storeObserve(t, s, storeExchange(t, 5, "items", "", map[string][]string{"X-Issued": {"late-value"}}))
	if got := m.Live("late-value"); got != "**********" {
		t.Fatalf("diagnostic %q", got)
	}
	// Learning spent no ordinal; the earlier request still gets the first one.
	storeObserve(t, s, storeExchange(t, 2, "late-value", "", nil))
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte(`"target":"pqlmasked00000001"`)) {
		t.Fatal(string(r.Exchanges[0]))
	}
}

func TestRelayStoreExchangeOriginalEncodingBound(t *testing.T) {
	for _, n := range []int{4096, 4097} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			f := storeExchange(t, 1, "items", "ok", nil)
			f.Request = round4JSON(t, map[string]any{"method": "GET", "target": "items", "headers": map[string][]string{"Accept-Encoding": {strings.Repeat("e", n)}}, "accept_encoding": []string{strings.Repeat("e", n)}})
			storeObserve(t, s, f)
			r := storeFinalize(t, s)
			var got struct {
				Request struct {
					Encoding struct{ Original *string } `json:"accept_encoding"`
				}
			}
			if err := json.Unmarshal(r.Exchanges[0], &got); err != nil {
				t.Fatal(err)
			}
			want := strings.Repeat("e", 4096)
			if n == 4097 {
				want = "pqlheader"
			}
			if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != want {
				t.Fatal(string(r.Exchanges[0]))
			}
		})
	}
}
func TestRelayStoreRefusalHeaderPolicy(t *testing.T) {
	m := livemask.New([]livemask.Credential{{Value: "test-secret"}}, nil)
	s := storeFixture(t, RelayStoreConfig{Masker: m, Request: livemask.HeaderPolicy{Declared: []string{"X-Key"}, Kept: []string{"X-Kept"}}})
	f := refusalFixture(t, "one", "GET", "/prefix/segment/items", []string{"X-Key: private", "X-Kept: test-secret", "X-Other: hidden", "User-Agent: agent"})
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Refusals[0], []byte(`"headers":[["X-Key","pqlmasked00000002"],["X-Kept","pqlmasked00000001"],["X-Other","pqlheader"],["User-Agent","agent"]]`)) {
		t.Fatal(string(r.Refusals[0]))
	}
}

func TestRelayStoreRelativeTargetBeforeMaskingPrefix(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{Masker: livemask.New([]livemask.Credential{{Value: "prefix"}}, nil)})
	f := refusalFixture(t, "one", "GET", "/prefix/segment/items", nil)
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Refusals[0], []byte(`"target":"items"`)) {
		t.Fatal(string(r.Refusals[0]))
	}
}
func TestRelayStoreScansReceivedTarget(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "pql-prefix-key"}}, nil)})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "ok", nil)
	f.Attribution = round4JSON(t, map[string]any{"closed": "completed", "raw_headers": []byte("GET /pql-prefix-key/segment/items HTTP/1.1\r\n\r\n")})
	storeObserve(t, s, f)
	if r := storeFinalize(t, s); !r.RequestLeak {
		t.Fatal("scan used only the reduced target")
	}
}
func TestRelayStorePreservesHeaderValueBytes(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
	f := storeExchange(t, 1, "items", "ok", nil)
	f.Attribution = round4JSON(t, map[string]any{"closed": "completed", "raw_headers": []byte("GET / HTTP/1.1\r\nUser-Agent: \u00a0kept\u00a0\r\n\r\n")})
	storeObserve(t, s, f)
	r := storeFinalize(t, s)
	if !bytes.Contains(r.Exchanges[0], []byte("[\"User-Agent\",\"\u00a0kept\u00a0\"]")) {
		t.Fatal(string(r.Exchanges[0]))
	}
}

func TestRelayStoreRefusalFactValidation(t *testing.T) {
	for _, row := range []struct {
		name, field string
		value       any
		want        string
	}{
		{"control", "status", 400, ""}, {"status", "status", 200, "invalid refusal status"}, {"rule", "rule", "other", "invalid refusal rule"}, {"incomplete", "incomplete", true, "invalid incomplete refusal"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			f := refusalFixture(t, "one", "GET", "/prefix/segment/items", nil)
			var record map[string]any
			if err := json.Unmarshal(f.Record, &record); err != nil {
				t.Fatal(err)
			}
			record[row.field] = row.value
			f.Record = round4JSON(t, record)
			storeObserve(t, s, f)
			err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"})
			if row.want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || err.Error() != row.want {
				t.Fatalf("got %v want %s", err, row.want)
			}
		})
	}
}

func TestRelayStoreRefusalLineExactBoundary(t *testing.T) {
	const empty = `{"part":"refusal","key":{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1},"rule":"QL29","status":400,"request":{"method":"GET","target":"items","target_sha256":"2aca2dcc23bfbcfbd309e4310888b8fe12f43ae06f93f77cf864f8fa0103f018","headers":[["Accept",""]],"body_bytes":11,"truncated":false,"headers_truncated":false,"accept_encoding":{"original":null,"forwarded":null}},"incomplete":false}` + "\n"
	for _, extra := range []int{0, 1} {
		t.Run(fmt.Sprint(extra), func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			f := refusalFixture(t, "one", "GET", "/prefix/segment/items", []string{"Accept: " + strings.Repeat("x", 65536-len(empty)+extra)})
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			var got struct{ Request relayRefusalRequest }
			if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
				t.Fatal(err)
			}
			if extra == 0 {
				if len(r.Refusals[0]) != 65536 || len(got.Request.Headers) != 1 || got.Request.HeadersTruncated {
					t.Fatalf("at bound: %d bytes %d headers cut=%v", len(r.Refusals[0]), len(got.Request.Headers), got.Request.HeadersTruncated)
				}
			} else {
				if len(r.Refusals[0]) > 65536 || len(got.Request.Headers) != 0 || !got.Request.HeadersTruncated || got.Request.Target == nil {
					t.Fatal("over-bound header was kept")
				}
			}
		})
	}
}

func TestRelayStoreBodySchemaBound(t *testing.T) {
	for _, row := range []struct {
		name, unit string
		count      int
	}{
		{"utf8_ascii", "x", 16777216},
		{"utf8_multibyte", "\u00e9", 16777216},
		{"base64", "\xff", 12582912},
	} {
		t.Run(row.name, func(t *testing.T) {
			if !relayBodyFits(strings.Repeat(row.unit, row.count)) {
				t.Fatal("body at schema bound refused")
			}
			if relayBodyFits(strings.Repeat(row.unit, row.count+1)) {
				t.Fatal("body past schema bound accepted")
			}
		})
	}
}

func TestRelayStoreHeaderSchemaCharacterBound(t *testing.T) {
	m := livemask.New(nil, nil)
	headers := collectRelayHeaders(m, []livemask.Header{{Name: "Accept", Value: strings.Repeat("\u00e9", 40000)}}, livemask.HeaderPolicy{})
	r := m.Finalize()
	if boundRelayHeaders(headers, m, &r) {
		t.Fatal("header within schema character bound replaced")
	}
	if r.Texts[headers[0].value.ref] != strings.Repeat("\u00e9", 40000) {
		t.Fatal("header value changed")
	}
}

func TestRelayStoreIncompleteHeaderKeptOnlyForScan(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{LeakMasker: livemask.New([]livemask.Credential{{Value: "pending-secret"}}, nil)})
	f := &relaywire.Refusal{Record: round4JSON(t, map[string]any{
		"invocation": "one", "rule": "QL34", "incomplete": true,
		"raw_headers": []byte("GET /prefix/segment/items HTTP/1.1\r\nAccept: kept\r\nUser-Agent: pending-secret\r\n"),
		"request":     map[string]any{"method": "GET", "target": "/prefix/segment/items", "body": []byte{}},
	})}
	storeObserve(t, s, f)
	if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	r := storeFinalize(t, s)
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got.Request.Headers, [][2]string{{"Accept", "kept"}}) || !got.Request.HeadersTruncated || !r.RequestLeak {
		t.Fatalf("headers %+v leak %v", got.Request, r.RequestLeak)
	}
}

func TestRelayStoreMaskedHeaderNameBoundary(t *testing.T) {
	for _, n := range []int{239, 240} {
		t.Run(fmt.Sprint(n), func(t *testing.T) {
			m := livemask.New(nil, nil)
			m.AddValue("q")
			s := storeFixture(t, RelayStoreConfig{Masker: m})
			f := refusalFixture(t, "one", "GET", "/prefix/segment/items", []string{strings.Repeat("X", n) + "q: value"})
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			var got struct{ Request relayRefusalRequest }
			if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
				t.Fatal(err)
			}
			want := strings.Repeat("X", n) + "pqlmasked00000001"
			if n == 240 {
				want = "pqlheader"
			}
			if !reflect.DeepEqual(got.Request.Headers, [][2]string{{want, "pqlheader"}}) || got.Request.HeadersTruncated {
				t.Fatalf("%+v", got.Request)
			}
		})
	}
}

func TestRelayStorePartialNextHeader(t *testing.T) {
	for _, tail := range []string{"User-Agent: pend", " continuation"} {
		t.Run(tail, func(t *testing.T) {
			s := storeFixture(t, RelayStoreConfig{})
			f := &relaywire.Refusal{Record: round4JSON(t, map[string]any{
				"invocation": "one", "rule": "QL34", "incomplete": true,
				"raw_headers": []byte("GET /prefix/segment/items HTTP/1.1\r\nAccept: kept\r\n" + tail),
				"request":     map[string]any{"method": "GET", "target": "/prefix/segment/items", "body": []byte{}},
			})}
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			r := storeFinalize(t, s)
			var got struct{ Request relayRefusalRequest }
			if err := json.Unmarshal(r.Refusals[0], &got); err != nil {
				t.Fatal(err)
			}
			want := [][2]string{}
			if tail == "User-Agent: pend" {
				want = append(want, [2]string{"Accept", "kept"})
			}
			if !reflect.DeepEqual(got.Request.Headers, want) || !got.Request.HeadersTruncated {
				t.Fatalf("%+v", got.Request)
			}
		})
	}
}

func TestRelayStoreDroppedHeadersTakeNoOrdinal(t *testing.T) {
	for _, kind := range []string{"count", "name"} {
		t.Run(kind, func(t *testing.T) {
			name := "Authorization"
			var headers []string
			if kind == "count" {
				for range 256 {
					headers = append(headers, "X-Other: hidden")
				}
			} else {
				name = strings.Repeat("X", 257)
			}
			headers = append(headers, name+": dropped-value")
			s := storeFixture(t, RelayStoreConfig{Request: livemask.HeaderPolicy{Declared: []string{name}}, Response: livemask.HeaderPolicy{ResponseCredentials: []string{"X-Issued"}}})
			f := refusalFixture(t, "one", "GET", "/prefix/segment/items", headers)
			storeObserve(t, s, f)
			if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
				t.Fatal(err)
			}
			storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
			storeObserve(t, s, storeExchange(t, 1, "items", "", map[string][]string{"X-Issued": {"kept-value"}}))
			r := storeFinalize(t, s)
			if !bytes.Contains(r.Refusals[0], []byte(`"headers_truncated":true`)) || !bytes.Contains(r.Exchanges[0], []byte(`["x-issued","pqlmasked00000001"]`)) {
				t.Fatalf("%s %s", r.Refusals[0], r.Exchanges[0])
			}
		})
	}
}

func TestNoSetSizeBoundWithoutWriter(t *testing.T) {
	for _, writing := range []bool{false, true} {
		s := storeFixture(t, RelayStoreConfig{SetLimit: 128})
		if writing {
			s.AccountFile(0)
		}
		storeObserve(t, s, &relaywire.ExchangeOpen{Invocation: "one", Position: 1})
		storeObserve(t, s, storeExchange(t, 1, "items", strings.Repeat("v", 256), nil))
		if s.Inputs().RecordingBound != writing {
			t.Fatalf("writing=%v inputs=%+v", writing, s.Inputs())
		}
		r := storeFinalize(t, s)
		if r.Unusable != writing {
			t.Fatalf("writing=%v unusable=%v", writing, r.Unusable)
		}
	}
}

func TestRelayStoreRelaunchContext(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	if err := s.OpenInvocation("one", RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/second"}); err != nil {
		t.Fatal(err)
	}
	if s.InvocationPath("one", "/prefix/segment/widgets") != "/widgets" || s.InvocationPath("one", "/prefix/second/widgets") != "/widgets" || s.InvocationPath("one", "/prefix/second_suffix/widgets") != "/prefix/second_suffix/widgets" || s.InvocationPath("other", "/prefix/second/widgets") != "/prefix/second/widgets" {
		t.Fatal("segment resolution")
	}
	if s.contexts["one"].TargetPrefix != "/prefix/second" {
		t.Fatal("relaunch retained old prefix")
	}
}

func TestRelayStoreRelaunchRefusals(t *testing.T) {
	s := storeFixture(t, RelayStoreConfig{})
	if err := s.OpenInvocation("one", RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/second"}); err != nil {
		t.Fatal(err)
	}
	for _, prefix := range []string{"/prefix/segment", "/prefix/second"} {
		f := refusalFixture(t, "one", "GET", prefix+"/late", nil)
		storeObserve(t, s, f)
		if err := s.Refusal(f, RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}); err != nil {
			t.Fatal(err)
		}
	}
	result := storeFinalize(t, s)
	if len(result.Refusals) != 2 {
		t.Fatal(len(result.Refusals))
	}
	for _, line := range result.Refusals {
		var row struct{ Request struct{ Target *string } }
		if err := json.Unmarshal(line, &row); err != nil {
			t.Fatal(err)
		}
		if row.Request.Target == nil || *row.Request.Target != "late" {
			t.Fatalf("record %s", line)
		}
	}
}
