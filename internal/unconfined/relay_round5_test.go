package unconfined

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayKeyConstraintsRound5(t *testing.T) {
	step := `{"kind":"step","runbook":"a","step":"b","position":1,"words":["x"],"env":["A"]}`
	probe := string(refusalKey)
	tool := `{"kind":"tool_call","start":{"kind":"server_start","runbook":null,"family":null,"occurrence":1},"tool":"x","arguments":{},"position":1}`
	enumeration := `{"kind":"enumeration","when":"before","page":1}`
	rows := []struct {
		name, base, field string
		value             any
	}{
		{"65words", step, "words", strings.Fields(strings.Repeat("x ", 65))},
		{"257runes", step, "words", []string{strings.Repeat("é", 257)}},
		{"emptyword", step, "words", []string{""}},
		{"colon", step, "runbook", "a:b"}, {"control", step, "runbook", "a\u0001"},
		{"envstart", step, "env", []string{"1A"}}, {"envlength", step, "env", []string{strings.Repeat("A", 129)}},
		{"familyjoined", probe, "family", "mcp|sync"}, {"familyunknown", probe, "family", "other"},
		{"when", enumeration, "when", "during"},
		{"startextra", tool, "start", map[string]any{"kind": "server_start", "runbook": nil, "family": nil, "occurrence": 1, "extra": true}},
		{"startzero", tool, "start", map[string]any{"kind": "server_start", "runbook": nil, "family": nil, "occurrence": 0}},
		{"emptytool", tool, "tool", ""}, {"probenumber", probe, "probe", 1},
	}
	args := map[string]any{}
	for i := 0; i < 257; i++ {
		args[fmt.Sprint(i)] = nil
	}
	rows = append(rows, struct {
		name, base, field string
		value             any
	}{"257args", tool, "arguments", args})
	for _, r := range rows {
		t.Run(r.name, func(t *testing.T) {
			if err := validateRelayKey(json.RawMessage(r.base)); err != nil {
				t.Fatal("positive control", err)
			}
			var obj map[string]any
			if err := json.Unmarshal([]byte(r.base), &obj); err != nil {
				t.Fatal(err)
			}
			switch r.name {
			case "65words":
				obj[r.field] = strings.Fields(strings.Repeat("x ", 64))
			case "257runes":
				obj[r.field] = []string{strings.Repeat("é", 256)}
			case "envlength":
				obj[r.field] = []string{strings.Repeat("A", 128)}
			case "257args":
				limit := map[string]any{}
				for i := 0; i < 256; i++ {
					limit[fmt.Sprint(i)] = nil
				}
				obj[r.field] = limit
			}
			if err := validateRelayKey(round4JSON(t, obj)); err != nil {
				t.Fatal("held twin", err)
			}
			obj[r.field] = r.value
			if err := validateRelayKey(round4JSON(t, obj)); err == nil || err.Error() != "invalid refusal key" {
				t.Fatalf("constraint accepted: %v", err)
			}
		})
	}
	for _, family := range []string{"discovery", "bare", "byte_bound", "exit_codes", "store_unchanged", "determinism", "source_label", "error_path", "mcp", "sync", "key_leak"} {
		if err := validateRelayKey(bytes.ReplaceAll(refusalKey, []byte(`"bare"`), []byte(fmt.Sprintf("%q", family)))); err != nil {
			t.Fatal(family, err)
		}
	}
}

func TestRelayLateRefusalRound5(t *testing.T) {
	for _, closeError := range []string{"", "test-secret"} {
		for _, key := range []json.RawMessage{refusalKey, json.RawMessage(`{"kind":"server_start","runbook":null,"family":"mcp","occurrence":1}`)} {
			var out bytes.Buffer
			sink := &relayMemory{}
			c := &RelayClient{prefix: "prefix", writer: relaywire.NewWriter(&out, 8), masker: relayTestMask{}, sink: sink, running: map[string]bool{}, barriers: map[relayWindow]chan struct{}{}}
			if err := c.Open(relaywire.Open{Invocation: "one", Segment: "segment"}, RelayRefusalContext{Key: key}); err != nil {
				t.Fatal(err)
			}
			if got := c.refusalContexts["one"].targetPrefix; got != "/prefix/segment" {
				t.Fatal(got)
			}
			k := relayWindow{"one", "segment", ""}
			c.barriers[k] = make(chan struct{})
			if err := c.dispatch(&relaywire.Closed{Invocation: "one", Segment: "segment", Error: closeError}); err != nil {
				t.Fatal(err)
			}
			for _, raw := range sink.raw {
				if _, ok := raw.(*relaywire.Fault); ok {
					t.Fatal("awaited close also observed fault")
				}
			}
			f := refusalFixture(t, "one", "GET", "/prefix/segment/late", nil)
			var obj map[string]any
			if err := json.Unmarshal(f.Record, &obj); err != nil {
				t.Fatal(err)
			}
			obj["rule"], obj["status"] = "QL34", 409
			f.Record = round4JSON(t, obj)
			if err := c.dispatch(f); err != nil {
				t.Fatal(err)
			}
			var got struct {
				Key     json.RawMessage
				Request relayRefusalRequest
			}
			if len(sink.recorded) != 1 {
				t.Fatalf("records: %d", len(sink.recorded))
			}
			if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(got.Key, key) || got.Request.Target == nil || *got.Request.Target != "late" {
				t.Fatalf("%+v", got)
			}
		}
	}
	// Empty configuration prefix is rejected before any send.
	c := &RelayClient{}
	if err := c.Open(relaywire.Open{}, RelayRefusalContext{Key: refusalKey}); err == nil || err.Error() != "empty refusal target prefix" {
		t.Fatal(err)
	}
}

type recordedHeaderMask struct {
	relayTestMask
	values []string
	err    error
}

func (m *recordedHeaderMask) RecordedHeader(s string) (string, error) {
	m.values = append(m.values, s)
	if m.err != nil {
		return "", m.err
	}
	if keptRefusalHeader(s) || s == "X-Extra" {
		return s, nil
	}
	return "recorded-" + s, nil
}
func TestRelayRecordedHeadersRound5(t *testing.T) {
	m := &recordedHeaderMask{}
	f := refusalFixture(t, "one", "GET", "/prefix/segment/", []string{"Accept: a", "Accept-Encoding: gzip", "Content-Encoding: identity", "Content-Length: 0", "Content-Type: text/plain", "User-Agent: agent", "X-Extra: hidden"})
	var obj map[string]any
	if err := json.Unmarshal(f.Record, &obj); err != nil {
		t.Fatal(err)
	}
	request, ok := obj["request"].(map[string]any)
	if !ok {
		t.Fatal("fixture request is not an object")
	}
	request["accept_encoding"] = []string{"wrong"}
	f.Record = round4JSON(t, obj)
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(refusalDispatch(t, f, m), &got); err != nil {
		t.Fatal(err)
	}
	want := [][2]string{{"Accept", "recorded-a"}, {"Accept-Encoding", "recorded-gzip"}, {"Content-Encoding", "recorded-identity"}, {"Content-Length", "recorded-0"}, {"Content-Type", "recorded-text/plain"}, {"User-Agent", "recorded-agent"}, {"X-Extra", "pqlheader"}}
	if fmt.Sprint(got.Request.Headers) != fmt.Sprint(want) || len(m.values) != 13 || got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "recorded-gzip" {
		t.Fatalf("%+v values %v", got, m.values)
	}
	m.err = errors.New("scan failed")
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: m, refusalContexts: map[string]RelayRefusalContext{"one": {Key: refusalKey, targetPrefix: "/prefix/segment"}}}
	if err := c.dispatch(f); !errors.Is(err, m.err) || len(sink.recorded) != 0 {
		t.Fatalf("%v records %d", err, len(sink.recorded))
	}
	// Whole-value credential masking wins over the request keep list.
	c.masker = relayTestMask{}
	c.credentialHeaders = map[string]bool{"content-type": true}
	if err := c.dispatch(f); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Headers[4] != [2]string{"Content-Type", "pqlmasked00000001"} {
		t.Fatal(got.Request.Headers)
	}
}

type wrongFrameMask struct{ relayTestMask }

func (wrongFrameMask) Frame(relaywire.Frame) (relaywire.Frame, error) {
	return &relaywire.EngineResult{}, nil
}
func TestRelayMaskFrameTypeRound5(t *testing.T) {
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: wrongFrameMask{}}
	if err := c.dispatch(refusalFixture(t, "", "GET", "/", nil)); err == nil || err.Error() != "masker changed frame type" || len(sink.recorded) != 0 {
		t.Fatalf("%v recorded %d", err, len(sink.recorded))
	}
}

func TestRelayIncompleteRawHeadersRound5(t *testing.T) {
	f := &relaywire.Refusal{Record: round4JSON(t, relay.Refusal{Invocation: "one", Rule: "QL34", Incomplete: true, Truncated: true, RawHeaders: []byte("GET /prefix/segment/path HTTP/1.1\r\nAccept: kept\r\nUser-Agent: dropped\r\n"), Request: relay.Request{Method: "GET", Target: "/prefix/segment/path"}})}
	var got struct {
		Request    *relayRefusalRequest
		Incomplete bool
		Status     *int
		Rule       string
	}
	if err := json.Unmarshal(refusalDispatch(t, f, relayTestMask{}), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Incomplete || got.Rule != "QL34" || got.Status != nil || got.Request == nil || !got.Request.Truncated || !got.Request.HeadersTruncated || fmt.Sprint(got.Request.Headers) != "[[Accept kept]]" {
		t.Fatalf("%+v", got)
	}
}

func TestRelayRawTargetDigestRound5(t *testing.T) {
	for _, r := range []struct {
		target string
		want   *string
	}{
		{"http://h/prefix/segment/cb", strptr("cb")}, {"http://h/elsewhere", nil}, {"/prefix/segment/cb?redirect_uri=http://x/y", strptr("cb?redirect_uri=http://x/y")},
	} {
		var got struct{ Request relayRefusalRequest }
		if err := json.Unmarshal(refusalDispatch(t, refusalFixture(t, "one", "GET", r.target, nil), relayTestMask{}), &got); err != nil {
			t.Fatal(err)
		}
		if got.Request.Digest != fmt.Sprintf("%x", sha256.Sum256([]byte(r.target))) || (got.Request.Target == nil) != (r.want == nil) || r.want != nil && *got.Request.Target != *r.want {
			t.Fatalf("%+v", got)
		}
	}
}

// The separate original field still describes the request after the header-pair
// bound leaves its Accept-Encoding line out.
func TestRelayEncodingOutsideHeaderBoundRound5(t *testing.T) {
	for _, n := range []int{255, 256} {
		headers := make([]string, n)
		for i := range headers {
			headers[i] = "X-Other: value"
		}
		headers = append(headers, "Accept-Encoding: test-secret")
		var got struct{ Request relayRefusalRequest }
		if err := json.Unmarshal(refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/", headers), relayTestMask{}), &got); err != nil {
			t.Fatal(err)
		}
		want := "pqlmasked00000001"
		if n == 256 {
			want = "pqlheader"
		}
		if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != want || len(got.Request.Headers) != 256 || got.Request.HeadersTruncated != (n == 256) {
			t.Fatalf("n %d: %+v", n, got)
		}
	}
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: relayTestMask{}, credentialHeaders: map[string]bool{"accept-encoding": true}}
	if err := c.dispatch(refusalFixture(t, "", "GET", "/", []string{"Accept-Encoding: private"})); err != nil {
		t.Fatal(err)
	}
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "pqlheader" || fmt.Sprint(got.Request.Headers) != "[[Accept-Encoding pqlmasked00000001]]" {
		t.Fatalf("%+v", got)
	}
}
