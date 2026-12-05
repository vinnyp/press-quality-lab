package unconfined

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

var refusalKey = json.RawMessage(`{"kind":"probe","family":"bare","probe":null,"words":[],"occurrence":1}`)

func refusalFixture(t *testing.T, id, method, target string, headers []string) *relaywire.Refusal {
	t.Helper()
	raw := []byte(method + " " + target + " HTTP/1.1\r\n" + strings.Join(headers, "\r\n") + "\r\n\r\n")
	r := relay.Refusal{Invocation: id, Rule: "QL29", Status: 400, RawHeaders: raw, Request: relay.Request{Method: method, Target: target, Body: []byte("test-secret")}}
	for _, line := range headers {
		name, value, _ := strings.Cut(line, ":")
		if strings.EqualFold(name, "Accept-Encoding") {
			r.Request.OriginalEncoding = append(r.Request.OriginalEncoding, strings.TrimSpace(value))
		}
	}
	data, err := json.Marshal(r)
	if err != nil {
		t.Fatal(err)
	}
	return &relaywire.Refusal{Record: data}
}
func refusalDispatch(t *testing.T, f *relaywire.Refusal, mask RelayMasker) []byte {
	t.Helper()
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: mask, credentialHeaders: map[string]bool{"x-api-key": true}, refusalContexts: map[string]RelayRefusalContext{"one": {Key: refusalKey, targetPrefix: "/prefix/segment"}}}
	before := append([]byte(nil), f.Record...)
	if err := c.dispatch(f); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(f.Record, before) {
		t.Fatal("raw frame mutated")
	}
	line := relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record
	assertRefusalSchema(t, line)
	return line
}
func objectFields(t *testing.T, value map[string]json.RawMessage, want string) {
	t.Helper()
	names := make([]string, 0, len(value))
	for name := range value {
		names = append(names, name)
	}
	sort.Strings(names)
	if strings.Join(names, ",") != want {
		t.Fatalf("schema fields: %v", names)
	}
}

// The bounds and field sets here are literals from $defs/refusal and
// refusal_request, independent of the production encoder and its types.
func assertRefusalSchema(t *testing.T, line []byte) {
	t.Helper()
	if len(line) > 65536 || len(line) == 0 || line[len(line)-1] != '\n' {
		t.Fatalf("line bound/newline: %d", len(line))
	}
	var record map[string]json.RawMessage
	if err := json.Unmarshal(line, &record); err != nil {
		t.Fatal(err)
	}
	objectFields(t, record, "incomplete,key,part,request,rule,status")
	if string(record["part"]) != `"refusal"` {
		t.Fatal("part")
	}
	var rule string
	if err := json.Unmarshal(record["rule"], &rule); err != nil {
		t.Fatal(err)
	}
	if rule != "QL29" && rule != "QL34" && rule != "QL44" {
		t.Fatal("rule")
	}
	var incomplete bool
	if err := json.Unmarshal(record["incomplete"], &incomplete); err != nil {
		t.Fatal(err)
	}
	if incomplete {
		if rule != "QL34" || string(record["status"]) != "null" {
			t.Fatal("incomplete")
		}
	} else if string(record["status"]) != "null" {
		var status int
		if err := json.Unmarshal(record["status"], &status); err != nil {
			t.Fatal(err)
		}
		if status < 400 || status > 599 {
			t.Fatal("status")
		}
	}
	if string(record["key"]) != "null" {
		var key map[string]json.RawMessage
		if err := json.Unmarshal(record["key"], &key); err != nil {
			t.Fatal(err)
		}
		objectFields(t, key, "family,kind,occurrence,probe,words")
		if string(key["kind"]) != `"probe"` || string(key["family"]) != `"bare"` || string(key["probe"]) != "null" {
			t.Fatal("probe key")
		}
		var words []string
		var occurrence int
		if err := json.Unmarshal(key["words"], &words); err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(key["occurrence"], &occurrence); err != nil {
			t.Fatal(err)
		}
		if words == nil || occurrence < 1 {
			t.Fatal("key bounds")
		}
	}
	if string(record["request"]) == "null" {
		return
	}
	var request map[string]json.RawMessage
	if err := json.Unmarshal(record["request"], &request); err != nil {
		t.Fatal(err)
	}
	objectFields(t, request, "accept_encoding,body_bytes,headers,headers_truncated,method,target,target_sha256,truncated")
	var method, digest string
	if err := json.Unmarshal(request["method"], &method); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[A-Z]{1,16}$`).MatchString(method) {
		t.Fatal("method bound")
	}
	if err := json.Unmarshal(request["target_sha256"], &digest); err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(digest) {
		t.Fatal("digest pattern")
	}
	var target *string
	if err := json.Unmarshal(request["target"], &target); err != nil {
		t.Fatal(err)
	}
	if target != nil && len(*target) > 65536 {
		t.Fatal("target bound")
	}
	var headers [][]string
	if err := json.Unmarshal(request["headers"], &headers); err != nil {
		t.Fatal(err)
	}
	if headers == nil || len(headers) > 256 {
		t.Fatal("header maxItems/type")
	}
	for _, h := range headers {
		if len(h) != 2 || len(h[0]) > 256 || len(h[1]) > 65536 {
			t.Fatal("header bounds")
		}
		if string(record["key"]) == "null" && !regexp.MustCompile(`^(pqlheader|pqlmasked[0-9a-f]{8})$`).MatchString(h[1]) {
			t.Fatal("null key header")
		}
	}
	var count int64
	if err := json.Unmarshal(request["body_bytes"], &count); err != nil {
		t.Fatal(err)
	}
	if count < 0 || count > 9007199254740991 {
		t.Fatal("body bound")
	}
	for _, name := range []string{"truncated", "headers_truncated"} {
		var flag bool
		if err := json.Unmarshal(request[name], &flag); err != nil {
			t.Fatal(err)
		}
	}
	var enc map[string]json.RawMessage
	if err := json.Unmarshal(request["accept_encoding"], &enc); err != nil {
		t.Fatal(err)
	}
	objectFields(t, enc, "forwarded,original")
	var original *string
	if err := json.Unmarshal(enc["original"], &original); err != nil {
		t.Fatal(err)
	}
	if original != nil && len(*original) > 4096 {
		t.Fatal("encoding bound")
	}
	if string(enc["forwarded"]) != "null" {
		t.Fatal("forwarded")
	}
	if string(record["key"]) == "null" && (target != nil || original != nil && *original != "pqlheader") {
		t.Fatal("null key reduction")
	}
}

func TestRelayRefusalSchemaAndReduction(t *testing.T) {
	rows := []struct {
		name, id, method, target string
		headers                  []string
		null, cut                bool
	}{
		{name: "keyed", id: "one", method: "GET", target: "/prefix/segment/path?q=x", headers: []string{"Z: first", "A: second", "Z: third"}},
		{name: "unknowncredentials", method: "GET", target: "/private", headers: []string{"Authorization: Bearer unknown", "Cookie: unknown-cookie", "Proxy-Authorization: unknown-proxy", "X-Api-Key: unknown-key", "Other: unknown"}},
		{name: "methodlimit", id: "one", method: strings.Repeat("A", 16), target: "/prefix/segment/"},
		{name: "methodover", id: "one", method: strings.Repeat("A", 17), target: "/prefix/segment/", null: true},
		{name: "lowercase", method: "get", target: "/", null: true},
		{name: "html", id: "one", method: "GET", target: "/prefix/segment/<", headers: []string{"X: <"}},
		{name: "encodinglimit", id: "one", method: "GET", target: "/prefix/segment/", headers: []string{"Accept-Encoding: " + strings.Repeat("e", 4096)}},
		{name: "encodingover", id: "one", method: "GET", target: "/prefix/segment/", headers: []string{"Accept-Encoding: " + strings.Repeat("e", 4097)}},
		{name: "nameover", id: "one", method: "GET", target: "/prefix/segment/", headers: []string{strings.Repeat("N", 257) + ": x", "Keep: y"}, cut: true},
		{name: "targetover", id: "one", method: "GET", target: "/prefix/segment/" + strings.Repeat("t", 70000)},
		{name: "headerorder", id: "one", method: "GET", target: "/prefix/segment/" + strings.Repeat("t", 30000), headers: []string{"Accept: " + strings.Repeat("a", 20000), "User-Agent: " + strings.Repeat("b", 20000)}, cut: true},
	}
	for _, n := range []int{256, 257} {
		headers := make([]string, n)
		for i := range headers {
			headers[i] = fmt.Sprintf("X-%d: v", i)
		}
		rows = append(rows, struct {
			name, id, method, target string
			headers                  []string
			null, cut                bool
		}{fmt.Sprint("count", n), "one", "GET", "/prefix/segment/", headers, false, n > 256})
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			line := refusalDispatch(t, refusalFixture(t, row.id, row.method, row.target, row.headers), relayTestMask{})
			var got struct{ Request *relayRefusalRequest }
			if err := json.Unmarshal(line, &got); err != nil {
				t.Fatal(err)
			}
			if row.null {
				if got.Request != nil {
					t.Fatal("unrepresentable request retained")
				}
				return
			}
			if got.Request == nil {
				t.Fatal("request unnecessarily removed")
			}
			if got.Request.BodyBytes != 11 {
				t.Fatal("body fact")
			}
			if got.Request.HeadersTruncated != row.cut {
				t.Fatal("truncation flag")
			}
			if row.name == "keyed" {
				if got.Request.Target == nil || *got.Request.Target != "path?q=x" || !reflect.DeepEqual(got.Request.Headers, [][2]string{{"Z", "pqlheader"}, {"A", "pqlheader"}, {"Z", "pqlheader"}}) {
					t.Fatal("relative target/header order")
				}
			}
			if row.name == "headerorder" && (len(got.Request.Headers) != 1 || got.Request.Headers[0][0] != "Accept") {
				t.Fatal("last header not removed first")
			}
			if row.name == "unknowncredentials" {
				for _, h := range got.Request.Headers[:4] {
					if h[1] != "pqlmasked00000001" {
						t.Fatal("unknown credential not tokenized")
					}
				}
			}
			if row.name == "html" && bytes.Contains(line, []byte(`\u003c`)) {
				t.Fatal("HTML escaped record")
			}
			if row.name == "encodingover" && (got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "pqlheader") {
				t.Fatal("overlong original retained")
			}
			if row.name == "encodinglimit" && (got.Request.Encoding.Original == nil || len(*got.Request.Encoding.Original) != 4096) {
				t.Fatal("encoding limit removed")
			}
			if row.name == "targetover" && got.Request.Target != nil {
				t.Fatal("oversized target retained")
			}
		})
	}
}

// A typed masker deliberately discards unknown fields. Facts must not depend
// on an extra field surviving its round trip.
type typedRefusalMask struct{ relayTestMask }

func (m typedRefusalMask) Frame(f relaywire.Frame) (relaywire.Frame, error) {
	refusal, ok := f.(*relaywire.Refusal)
	if !ok {
		return m.relayTestMask.Frame(f)
	}
	var r relay.Refusal
	if err := json.Unmarshal(refusal.Record, &r); err != nil {
		return nil, err
	}
	if bytes.Contains(refusal.Record, []byte(`"body_bytes"`)) {
		return nil, errors.New("facts injected before Frame")
	}
	r.Request.Body = []byte("masked-body-with-different-length")
	r.Request.Target = strings.ReplaceAll(r.Request.Target, "test-secret", "pqlmasked00000001")
	data, err := json.Marshal(r)
	return &relaywire.Refusal{Record: data}, err
}
func TestRelayRefusalTypedMaskAndTruncation(t *testing.T) {
	f := refusalFixture(t, "one", "GET", "/prefix/segment/test-secret", nil)
	line := refusalDispatch(t, f, typedRefusalMask{})
	var got struct{ Request *relayRefusalRequest }
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	want := fmt.Sprintf("%x", sha256.Sum256([]byte("/prefix/segment/pqlmasked00000001")))
	if got.Request.BodyBytes != 11 || got.Request.Digest != want {
		t.Fatal("pre-mask facts lost")
	}
	var raw map[string]any
	if err := json.Unmarshal(f.Record, &raw); err != nil {
		t.Fatal(err)
	}
	raw["truncated"], raw["headers_truncated"] = true, true
	var err error
	f.Record, err = json.Marshal(raw)
	if err != nil {
		t.Fatal(err)
	}
	line = refusalDispatch(t, f, relayTestMask{})
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if !got.Request.Truncated || !got.Request.HeadersTruncated {
		t.Fatal("relay flags lost")
	}
	f.Record, err = json.Marshal(relay.Refusal{Invocation: "one", Rule: "QL34", Incomplete: true, Truncated: true, HeadersTruncated: true, RequestTruncated: true, Request: relay.Request{Method: "GET"}})
	if err != nil {
		t.Fatal(err)
	}
	line = refusalDispatch(t, f, relayTestMask{})
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request != nil {
		t.Fatal("degraded request retained")
	}
}

func TestRelayFaultDoesNotReleaseBarrier(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	sink := &relayMemory{}
	key := relayWindow{"one", "s", ""}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 8), done: make(chan struct{}), sink: sink, masker: relayTestMask{}, running: map[string]bool{"one": true}, barriers: map[relayWindow]chan struct{}{}, facts: map[string]RelayFacts{}, clock: time.Now()}
	c.ready = c.clock
	result := make(chan error, 1)
	go func() { result <- c.Close(context.Background(), relaywire.Close{Invocation: "one", Segment: "s"}) }()
	if _, err := relaywire.NewReader(r, 8).Read(); err != nil {
		t.Fatal(err)
	}
	c.mu.Lock()
	barrier := c.barriers[key]
	c.mu.Unlock()
	if err := c.dispatch(&relaywire.Fault{Invocation: "one", Cause: "recording_bound"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-barrier:
		t.Fatal("Fault released barrier")
	default:
	}
	if err := c.dispatch(&relaywire.Exchange{Invocation: "one", Class: "answered", Request: json.RawMessage(`{}`), Response: json.RawMessage(`null`), Timing: json.RawMessage(`{"start":0,"end":1}`), Attribution: json.RawMessage(`{}`)}); err != nil {
		t.Fatal(err)
	}
	if len(sink.recorded) != 1 {
		t.Fatal("exchange not delivered")
	}
	if err := c.dispatch(&relaywire.Closed{Invocation: "one", Segment: "s"}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-barrier:
	default:
		t.Fatal("Closed did not release barrier")
	}
	if err := <-result; err != nil {
		t.Fatal(err)
	}
}

func TestRelayGracefulStopDeadline(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	// A write larger than the pipe capacity remains in flight until stop's deadline.
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 1<<20), faulted: make(chan struct{}), running: map[string]bool{}}
	sent := make(chan error, 1)
	go func() { sent <- c.send(&relaywire.Open{Invocation: strings.Repeat("x", 1<<20)}) }()
	deadline := time.Now().Add(time.Second)
	for c.writeMu.TryLock() {
		c.writeMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("write did not begin")
		}
		time.Sleep(time.Millisecond)
	}
	err = c.stopInput()
	if !errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("graceful deadline lost: %v", err)
	}
	if err := <-sent; err == nil {
		t.Fatal("blocked write succeeded")
	}
}

func TestRelayRefusalMissingFacts(t *testing.T) {
	original := refusalFixture(t, "", "GET", "/", nil)
	for _, field := range []string{"target", "body"} {
		t.Run(field, func(t *testing.T) {
			var r map[string]json.RawMessage
			if err := json.Unmarshal(original.Record, &r); err != nil {
				t.Fatal(err)
			}
			var request map[string]json.RawMessage
			if err := json.Unmarshal(r["request"], &request); err != nil {
				t.Fatal(err)
			}
			delete(request, field)
			var err error
			r["request"], err = json.Marshal(request)
			if err != nil {
				t.Fatal(err)
			}
			data, err := json.Marshal(r)
			if err != nil {
				t.Fatal(err)
			}
			_, err = encodeOriginalRelayRefusal(&relaywire.Refusal{Record: data}, original, RelayRefusalContext{}, relayTestMask{}, nil)
			if err == nil || err.Error() != "refusal missing target or body" {
				t.Fatalf("missing facts silently accepted: %v", err)
			}
		})
	}
}

func TestRelayRefusalExactLine(t *testing.T) {
	original := refusalFixture(t, "", "GET", "/", nil)
	masked, err := (relayTestMask{}).Frame(original)
	if err != nil {
		t.Fatal(err)
	}
	line, err := encodeOriginalRelayRefusal(original, relayFrameAs[*relaywire.Refusal](t, masked), RelayRefusalContext{}, relayTestMask{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"part":"refusal","key":null,"rule":"QL29","status":400,"request":{"method":"GET","target":null,"target_sha256":"8a5edab282632443219e051e4ade2d1d5bbc671c781051bf1437897cbdfea0f1","headers":[],"body_bytes":11,"truncated":false,"headers_truncated":false,"accept_encoding":{"original":null,"forwarded":null}},"incomplete":false}` + "\n"
	if string(line) != want {
		t.Fatalf("exact refusal line:\n%s", line)
	}
	assertRefusalSchema(t, line)
}

func TestRelayCallbackAbortSkipWait(t *testing.T) {
	c := &RelayClient{ended: make(chan struct{}), masker: relayTestMask{}}
	c.once.Do(func() {}) // This row isolates joining, without starting a process.
	sink := &abortRelaySink{c: c, returned: make(chan error, 1)}
	c.sink = sink
	done := make(chan error, 1)
	go func() { done <- c.dispatch(&relaywire.Fault{Cause: "synthetic"}) }()
	t.Cleanup(func() {
		close(c.ended)
		if err := <-done; err != nil {
			t.Error(err)
		}
	})
	select {
	case err := <-sink.returned:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("callback waited for reader")
	}
}

func TestRelayRefusalWithoutStatus(t *testing.T) {
	for _, incomplete := range []bool{false, true} {
		r := relay.Refusal{Rule: "QL34", Incomplete: incomplete, Request: relay.Request{Method: "GET", Target: "/"}}
		data, err := json.Marshal(r)
		if err != nil {
			t.Fatal(err)
		}
		line := refusalDispatch(t, &relaywire.Refusal{Record: data}, relayTestMask{})
		var got map[string]json.RawMessage
		if err := json.Unmarshal(line, &got); err != nil {
			t.Fatal(err)
		}
		if string(got["status"]) != "null" {
			t.Fatal("absent status was not null")
		}
	}
}

func TestRelayExchangeOriginalEncodingBound(t *testing.T) {
	for _, n := range []int{4096, 4097} {
		request, err := json.Marshal(map[string]any{"accept_encoding": []string{strings.Repeat("e", n)}})
		if err != nil {
			t.Fatal(err)
		}
		f := &relaywire.Exchange{Request: request, Attribution: json.RawMessage(`{}`)}
		c := &RelayClient{masker: relayTestMask{}}
		masked, err := c.maskRawHeaders(f)
		if err != nil {
			t.Fatal(err)
		}
		var got struct {
			Encoding []string `json:"accept_encoding"`
		}
		if err := json.Unmarshal(relayFrameAs[*relaywire.Exchange](t, masked).Request, &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Encoding) != 1 || n == 4096 && len(got.Encoding[0]) != 4096 || n == 4097 && got.Encoding[0] != "pqlheader" {
			t.Fatal("exchange original encoding bound")
		}
	}
}

func TestRelayRefusalBoundsIncludeKey(t *testing.T) {
	original := refusalFixture(t, "one", "GET", "/prefix/segment/", []string{"Accept: " + strings.Repeat("h", 5000)})
	masked, err := (relayTestMask{}).Frame(original)
	if err != nil {
		t.Fatal(err)
	}
	key := json.RawMessage(`{"kind":"probe","family":"bare","probe":null,"words":["` + strings.Repeat("k", 63000) + `"],"occurrence":1}`)
	line, err := encodeOriginalRelayRefusal(original, relayFrameAs[*relaywire.Refusal](t, masked), RelayRefusalContext{Key: key, targetPrefix: "/prefix/segment"}, relayTestMask{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	assertRefusalSchema(t, line)
	var got struct {
		Key     json.RawMessage
		Request *relayRefusalRequest
	}
	if err := json.Unmarshal(line, &got); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got.Key, key) || got.Request == nil || len(got.Request.Headers) != 0 || !got.Request.HeadersTruncated {
		t.Fatal("line bound omitted key overhead")
	}
}
