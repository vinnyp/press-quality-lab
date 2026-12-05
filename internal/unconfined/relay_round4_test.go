package unconfined

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayRefusalTargetsRound4(t *testing.T) {
	for _, row := range []struct {
		target string
		want   *string
	}{
		{"/prefix/segment?q=x", strptr("?q=x")},
		{"http://user:pass@example.invalid/prefix/segment/path?q=x", strptr("path?q=x")},
		{"/prefix/segment", strptr("")}, {"/prefix/segment/", strptr("")}, {"/elsewhere", nil}, {"/prefix/segment-other", nil},
	} {
		line := refusalDispatch(t, refusalFixture(t, "one", "GET", row.target, nil), relayTestMask{})
		var got struct{ Request relayRefusalRequest }
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		if (got.Request.Target == nil) != (row.want == nil) || row.want != nil && *got.Request.Target != *row.want {
			t.Fatalf("%s: %#v", row.target, got.Request.Target)
		}
	}
}
func strptr(s string) *string { return &s }

func TestRelayRefusalHeadersRound4(t *testing.T) {
	f := refusalFixture(t, "one", "GET", "/prefix/segment/", []string{"Host: private.invalid", "Connection: keep-alive", "X-Undeclared-Token: hidden", "Accept: test-secret", "Authorization: Bearer first", " second"})
	line := refusalDispatch(t, f, relayTestMask{})
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"Host", "pqlheader"}, {"Connection", "pqlheader"}, {"X-Undeclared-Token", "pqlheader"}, {"Accept", "***********"}, {"Authorization", (relayTestMask{}).Token("Bearer first second")}}
	if fmt.Sprint(got.Request.Headers) != fmt.Sprint(want) {
		t.Fatalf("%v != %v", got.Request.Headers, want)
	}
	// No blank terminator: the final header is incomplete even if it looks valid.
	var obj map[string]any
	if err := json.Unmarshal(f.Record, &obj); err != nil {
		t.Fatal(err)
	}
	obj["raw_headers"] = []byte("GET / HTTP/1.1\r\nAccept: retained\r\nUser-Agent: secret-prefix")
	f.Record = round4JSON(t, obj)
	line = refusalDispatch(t, f, relayTestMask{})
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Request.HeadersTruncated || len(got.Request.Headers) != 1 || got.Request.Headers[0][1] != "retained" {
		t.Fatalf("%+v", got.Request)
	}
}

func TestRelayRefusalHeaderCountRound4(t *testing.T) {
	headers := []string{strings.Repeat("N", 257) + ": omitted"}
	for i := 0; i < 256; i++ {
		headers = append(headers, fmt.Sprintf("X-%d: v", i))
	}
	line := refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/", headers), relayTestMask{})
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Request.Headers) != 256 || got.Request.Headers[255][0] != "X-255" || !got.Request.HeadersTruncated {
		t.Fatal("overlong name consumed a slot")
	}
}

type controlMask struct{ relayTestMask }

func (m controlMask) Frame(f relaywire.Frame) (relaywire.Frame, error) {
	f, e := m.relayTestMask.Frame(f)
	if e != nil {
		return nil, e
	}
	if r, ok := f.(*relaywire.Refusal); ok {
		r.Record = bytes.ReplaceAll(r.Record, []byte(`"one"`), []byte(`""`))
	}
	return f, nil
}
func TestRelayRefusalControlRound4(t *testing.T) {
	f := refusalFixture(t, "one", "GET", "/prefix/segment/", nil)
	var obj map[string]any
	if err := json.Unmarshal(f.Record, &obj); err != nil {
		t.Fatal(err)
	}
	obj["request_truncated"] = true
	f.Record = round4JSON(t, obj)
	line := refusalDispatch(t, f, controlMask{})
	var got struct {
		Key     json.RawMessage
		Request *relayRefusalRequest
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if string(got.Key) != string(refusalKey) || got.Request == nil || got.Request.Truncated {
		t.Fatalf("%s", line)
	}
}

type notKeptSink struct {
	relayMemory
	count int
}

func (s *notKeptSink) NotKept(*RelayRefusalNotKept) error { s.count++; return nil }
func TestRelayRefusalNotKeptRound4(t *testing.T) {
	key := json.RawMessage(`{"kind":"probe","family":"bare","probe":null,"words":["` + strings.Repeat("x", 70000) + `"],"occurrence":1}`)
	if err := validateRelayKey(key); err != nil {
		t.Fatal(err)
	}
	sink := &notKeptSink{}
	c := &RelayClient{sink: sink, masker: relayTestMask{}, refusalContexts: map[string]RelayRefusalContext{"one": {Key: key, TargetPrefix: "/prefix/segment"}}}
	if err := c.dispatch(refusalFixture(t, "one", "GET", "/prefix/segment/", nil)); err != nil {
		t.Fatal(err)
	}
	if len(sink.raw) != 1 || len(sink.recorded) != 0 || sink.count != 1 {
		t.Fatalf("raw %d records %d not-kept %d", len(sink.raw), len(sink.recorded), sink.count)
	}
}
func TestRelayOpenContextRound4(t *testing.T) {
	var out bytes.Buffer
	c := &RelayClient{writer: relaywire.NewWriter(&out, 8), running: map[string]bool{}, barriers: map[relayWindow]chan struct{}{}}
	good := RelayRefusalContext{Key: refusalKey, TargetPrefix: "/prefix/segment"}
	for _, bad := range []RelayRefusalContext{{Key: nil, TargetPrefix: good.TargetPrefix}, {Key: json.RawMessage(`{"kind":"probe"}`), TargetPrefix: good.TargetPrefix}, {Key: refusalKey}} {
		if err := c.Open(relaywire.Open{Invocation: "one"}, bad); err == nil || len(c.running) != 0 || out.Len() != 0 {
			t.Fatal("invalid context accepted")
		}
	}
	if err := c.Open(relaywire.Open{Invocation: "one"}, good); err != nil {
		t.Fatal(err)
	}
	k := relayWindow{"one", "", ""}
	c.barriers[k] = make(chan struct{})
	if err := c.dispatch(&relaywire.Closed{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	if len(c.refusalContexts) != 0 {
		t.Fatal("context survived Closed")
	}
	huge := relaywire.Open{Invocation: "two", Stimulus: json.RawMessage(`"` + strings.Repeat("x", int(relaywire.FrameLimit(8))) + `"`)}
	if err := c.Open(huge, good); err == nil || len(c.refusalContexts) != 0 {
		t.Fatal("failed send context survived")
	}
}
func TestRelayKeyShapesRound4(t *testing.T) {
	for _, key := range []string{
		string(refusalKey), `{"kind":"step","runbook":"a","step":"b","position":1,"words":[],"env":["KEY_1"]}`,
		`{"kind":"server_start","runbook":null,"family":null,"occurrence":1e1}`,
		`{"kind":"tool_call","start":{"kind":"server_start","runbook":null,"family":null,"occurrence":1},"tool":"x","arguments":{},"position":1.0}`,
		`{"kind":"enumeration","when":"before","page":2}`,
	} {
		if err := validateRelayKey(json.RawMessage(key)); err != nil {
			t.Fatal(key, err)
		}
		var obj map[string]json.RawMessage
		if err := json.Unmarshal([]byte(key), &obj); err != nil {
			t.Fatal(err)
		}
		obj["extra"] = json.RawMessage("true")
		bad := round4JSON(t, obj)
		if validateRelayKey(bad) == nil {
			t.Fatal("extra property accepted")
		}
	}
	for _, key := range []string{`null`, `{}`, `{"kind":"enumeration","when":"before","page":1.01}`, `{"kind":"enumeration","when":"before","page":"1"}`, `{"kind":"server_start","runbook":null,"family":null,"occurrence":0}`} {
		if validateRelayKey(json.RawMessage(key)) == nil {
			t.Fatal("invalid key", key)
		}
	}
}
func TestRelayExpiredWaitRound4(t *testing.T) {
	for _, stop := range []bool{false, true} {
		c, _ := startStub(t, "good")
		ctx, cancel := context.WithDeadline(context.Background(), c.clock.Add(-1))
		defer cancel()
		var err error
		if stop {
			_, err = c.Stop(ctx)
		} else {
			err = c.Close(ctx, relaywire.Close{Invocation: "one"})
		}
		var fault *RelayFault
		if !errors.As(err, &fault) || !errors.Is(err, context.DeadlineExceeded) {
			t.Fatalf("stop %v: %v", stop, err)
		}
	}
}
func TestRelayExchangeEncodingPreservedRound4(t *testing.T) {
	c := &RelayClient{masker: relayTestMask{}}
	raw := json.RawMessage(`{ "target":"<", "accept_encoding":["gzip"] }`)
	f := &relaywire.Exchange{Attribution: json.RawMessage("{}"), Request: raw}
	masked, err := c.maskRawHeaders(f)
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(relayFrameAs[*relaywire.Exchange](t, masked).Request, raw) {
		t.Fatal("request unnecessarily reencoded")
	}
}

type foldedMask struct {
	relayTestMask
	value string
}

func (m *foldedMask) Token(s string) string { m.value = s; return "pqlmasked00000001" }
func TestRelayFoldedHeaderTokenRound4(t *testing.T) {
	m := &foldedMask{}
	refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/", []string{"Authorization: Bearer first", " second"}), m)
	if m.value != "Bearer first second" {
		t.Fatalf("token input %q", m.value)
	}
}
func TestRelayStopCallbackRound4(t *testing.T) {
	c, _ := startStub(t, "good")
	sink := &stopCallbackSink{c: c}
	c.sink = sink
	// Dispatch directly, on the same goroutine as the callback.
	if err := c.dispatch(refusalFixture(t, "", "GET", "/", nil)); err != nil {
		t.Fatal(err)
	}
	var end *RelayEnd
	if !errors.As(sink.err, &end) {
		t.Fatalf("callback Stop: %v", sink.err)
	}
	if err := c.Abort(); err != nil {
		t.Fatal(err)
	}
}

type stopCallbackSink struct {
	relayMemory
	c   *RelayClient
	err error
}

func (s *stopCallbackSink) Observe(relaywire.Frame) error {
	_, s.err = s.c.Stop(context.Background())
	return nil
}

func TestRelayDegradedFlagsRound4(t *testing.T) {
	f := refusalFixture(t, "one", "GET", "/prefix/segment/", nil)
	var obj map[string]any
	if err := json.Unmarshal(f.Record, &obj); err != nil {
		t.Fatal(err)
	}
	obj["request_truncated"] = true
	delete(obj, "raw_headers")
	f.Record = round4JSON(t, obj)
	line := refusalDispatch(t, f, relayTestMask{})
	var got struct{ Request *relayRefusalRequest }
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request == nil || got.Request.Truncated {
		t.Fatal("request_truncated alone became degraded or body-truncated")
	}
}

func round4JSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

type closeCallbackSink struct {
	relayMemory
	c *RelayClient
}

func (s *closeCallbackSink) Observe(relaywire.Frame) error {
	return s.c.Close(context.Background(), relaywire.Close{Invocation: "one"})
}
func TestRelayCallbackCloseErrorCleanupRound4(t *testing.T) {
	var out bytes.Buffer
	c := &RelayClient{writer: relaywire.NewWriter(&out, 8), masker: relayTestMask{}, barriers: map[relayWindow]chan struct{}{}}
	c.sink = &closeCallbackSink{c: c}
	if err := c.dispatch(&relaywire.Fault{Invocation: "one", Cause: "synthetic"}); err != nil {
		t.Fatal(err)
	}
	if err := c.dispatch(&relaywire.Closed{Invocation: "one", Error: "failed"}); err != nil {
		t.Fatal(err)
	}
	if len(c.barrierErrors) != 0 || len(c.barrierDetached) != 0 || len(c.barriers) != 0 {
		t.Fatal("unawaited close retained barrier state")
	}
}
