package unconfined

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayHeaderNamesRound6(t *testing.T) {
	for _, id := range []string{"", "one"} {
		var got struct{ Request relayRefusalRequest }
		data := refusalDispatch(t, refusalFixture(t, id, "GET", "/prefix/segment/", []string{"X-test-secret: x"}), relayTestMask{})
		if err := json.Unmarshal(data, &got); err != nil {
			t.Fatal(err)
		}
		if fmt.Sprint(got.Request.Headers) != "[[X-pqlmasked00000001 pqlheader]]" {
			t.Fatal(string(data))
		}
	}
}

type blockingFrameMask struct {
	relayTestMask
	entered, release chan struct{}
}

func (m blockingFrameMask) Frame(f relaywire.Frame) (relaywire.Frame, error) {
	close(m.entered)
	<-m.release
	return m.relayTestMask.Frame(f)
}
func TestRelayMaskDoesNotBlockBudgetRound6(t *testing.T) {
	m := blockingFrameMask{entered: make(chan struct{}), release: make(chan struct{})}
	c := &RelayClient{masker: m, sink: &relayMemory{}}
	done := make(chan error, 1)
	go func() { done <- c.dispatch(refusalFixture(t, "", "GET", "/", nil)) }()
	<-m.entered
	snapshot := make(chan error, 1)
	go func() { _, err := (relayBudget{client: c}).Snapshot(); snapshot <- err }()
	select {
	case err := <-snapshot:
		if err != nil {
			t.Error(err)
		}
	case <-time.After(time.Second):
		t.Error("masking blocked budget snapshot")
	}
	close(m.release)
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

type nilRefusalMask struct{ relayTestMask }

func (nilRefusalMask) Frame(relaywire.Frame) (relaywire.Frame, error) {
	return (*relaywire.Refusal)(nil), nil
}
func TestRelayNilRefusalRound6(t *testing.T) {
	s := &relayMemory{}
	c := &RelayClient{sink: s, masker: nilRefusalMask{}}
	if err := c.dispatch(refusalFixture(t, "", "GET", "/", nil)); err == nil || err.Error() != "masker returned nil refusal" || len(s.recorded) != 0 {
		t.Fatalf("%v records %d", err, len(s.recorded))
	}
}

type droppedHeaderMask struct {
	relayTestMask
	values []string
	tokens int
}

func (m *droppedHeaderMask) RecordedHeader(s string) (string, error) {
	m.values = append(m.values, s)
	if s == "dropped" {
		return "", errors.New("dropped value scanned")
	}
	return m.relayTestMask.RecordedHeader(s)
}
func (m *droppedHeaderMask) Token(s string) string { m.tokens++; return m.relayTestMask.Token(s) }
func TestRelayDroppedHeaderMaskRound6(t *testing.T) {
	for _, header := range []string{"Accept: dropped", "Authorization: dropped", "Accept-Encoding: dropped"} {
		h := make([]string, 256)
		for i := range h {
			h[i] = "X-Other: x"
		}
		h = append(h, header)
		m := &droppedHeaderMask{}
		var got struct{ Request relayRefusalRequest }
		if err := json.Unmarshal(refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/", h), m), &got); err != nil {
			t.Fatal(err)
		}
		if len(got.Request.Headers) != 256 || !got.Request.HeadersTruncated || m.tokens != 0 || len(m.values) != 256 {
			t.Fatalf("%+v tokens %d values %d", got, m.tokens, len(m.values))
		}
	}
	// Oversized names do not cause their values to be scanned or tokenized.
	m := &droppedHeaderMask{}
	refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/", []string{strings.Repeat("X", 257) + ": dropped"}), m)
	if len(m.values) != 1 || m.tokens != 0 {
		t.Fatal(m)
	}
}
func TestRelayCutEncodingAndTerminatedIncompleteRound6(t *testing.T) {
	for _, terminated := range []bool{false, true} {
		raw := "GET /prefix/segment/path HTTP/1.1\r\nAccept: kept\r\nUser-Agent: agent\r\n"
		if terminated {
			raw += "\r\n"
		}
		f := &relaywire.Refusal{Record: round4JSON(t, relay.Refusal{Invocation: "one", Rule: "QL34", Incomplete: true, Truncated: true, RawHeaders: []byte(raw), Request: relay.Request{Method: "GET", Target: "/prefix/segment/path", OriginalEncoding: []string{"gzip"}}})}
		var got struct{ Request relayRefusalRequest }
		if err := json.Unmarshal(refusalDispatch(t, f, relayTestMask{}), &got); err != nil {
			t.Fatal(err)
		}
		if terminated {
			if got.Request.HeadersTruncated || fmt.Sprint(got.Request.Headers) != "[[Accept kept] [User-Agent agent]]" || got.Request.Encoding.Original != nil {
				t.Fatalf("%+v", got)
			}
		} else if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != "pqlheader" {
			t.Fatalf("%+v", got)
		}
	}
}
func TestRelayOpenWindowContextRound6(t *testing.T) {
	var out bytes.Buffer
	c := &RelayClient{prefix: "prefix", writer: relaywire.NewWriter(&out, 8), running: map[string]bool{}}
	first := RelayRefusalContext{Key: refusalKey}
	frame := relaywire.Open{Invocation: "one", Segment: "segment", Window: "start", Server: "server"}
	if err := c.Open(frame, first); err != nil {
		t.Fatal(err)
	}
	delete(c.running, "one")
	size := out.Len()
	if err := c.Open(frame, first); err == nil || err.Error() != "invocation already open" || out.Len() != size {
		t.Fatalf("%v", err)
	}
	frame.Window = "call"
	if err := c.Open(frame, RelayRefusalContext{Key: json.RawMessage(`{"kind":"enumeration","when":"before","page":1}`)}); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(c.refusalContexts["one"].Key, refusalKey) {
		t.Fatal("later window overwrote first key")
	}
}
func TestRelayDetachedThenCleanRound6(t *testing.T) {
	c := &RelayClient{masker: relayTestMask{}, sink: &relayMemory{}, barriers: map[relayWindow]chan struct{}{}, barrierDetached: map[relayWindow]bool{}}
	k := relayWindow{invocation: "one"}
	c.barriers[k] = make(chan struct{})
	c.barrierDetached[k] = true
	if err := c.dispatch(&relaywire.Closed{Invocation: "one", Error: "test-secret"}); err != nil {
		t.Fatal(err)
	}
	if len(c.barrierErrors) != 0 {
		t.Fatal("detached error stored")
	}
	c.barrierErrors = map[relayWindow]error{k: errors.New("stale")}
	c.barriers[k] = make(chan struct{})
	if err := c.dispatch(&relaywire.Closed{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	if err := c.barrierError(k); err != nil {
		t.Fatal(err)
	}
}

func TestRelayRefusalTrimMatchesPopRound6(t *testing.T) {
	h := make([]string, 256)
	for i := range h {
		h[i] = "Accept: " + strings.Repeat("\\", 400)
	}
	f := refusalFixture(t, "one", "GET", "/prefix/segment/", h)
	var got relayRefusalRecord
	data := refusalDispatch(t, f, relayTestMask{})
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request == nil || !got.Request.HeadersTruncated || len(got.Request.Headers) == 256 {
		t.Fatal("fixture did not trim")
	}
	want := got
	request := *got.Request
	want.Request = &request
	request.Headers = make([][2]string, 256)
	for i := range request.Headers {
		request.Headers[i] = [2]string{"Accept", strings.Repeat("\\", 400)}
	}
	for {
		b, err := marshalRelayRecord(want)
		if err != nil {
			t.Fatal(err)
		}
		b = append(b, '\n')
		if len(b) <= 65536 {
			if !bytes.Equal(data, b) {
				t.Fatal("binary search differs from pop-one")
			}
			break
		}
		request.Headers = request.Headers[:len(request.Headers)-1]
	}
}

// This row uses the process path so that the configuration prefix is exercised.
func TestRelayStartPrefixRound6(t *testing.T) {
	sink := &relayMemory{}
	config := relayConfig("refusal6")
	config.Prefix = strings.Repeat("a", 32)
	c, err := startRelay(context.Background(), relayStub(t), config, time.Now(), sink, relayTestMask{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
		requireGroupGone(t, c)
	}()
	seg := strings.Repeat("b", 16)
	if err := c.Open(relaywire.Open{Invocation: "one", Segment: seg}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	if err := c.Close(context.Background(), relaywire.Close{Invocation: "one", Segment: seg}); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.recorded) != 1 {
		t.Fatalf("records %d", len(sink.recorded))
	}
	var got struct{ Request relayRefusalRequest }
	if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Target == nil || *got.Request.Target != "late" {
		t.Fatalf("%+v", got)
	}
}

type detachedFailSink struct {
	relayMemory
	client chan *RelayClient
	err    error
}

func (s *detachedFailSink) Observe(f relaywire.Frame) error {
	fault, ok := f.(*relaywire.Fault)
	if !ok {
		return fmt.Errorf("unexpected frame %T", f)
	}
	c := <-s.client
	s.client <- c
	if fault.Cause == "trigger" {
		return c.Close(context.Background(), relaywire.Close{Invocation: "one"})
	}
	if fault.Cause != "***********" {
		return fmt.Errorf("unmasked fault %q", fault.Cause)
	}
	return s.err
}
func TestRelayDetachedSinkFailureRound6(t *testing.T) {
	sentinel := errors.New("fault sink failed")
	s := &detachedFailSink{client: make(chan *RelayClient, 1), err: sentinel}
	c, err := startRelay(context.Background(), relayStub(t), relayConfig("detach6"), time.Now(), s, relayTestMask{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
		requireGroupGone(t, c)
	}()
	s.client <- c
	if err := c.Open(relaywire.Open{Invocation: "one"}, RelayRefusalContext{Key: refusalKey}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-c.done:
	case <-time.After(5 * time.Second):
		t.Fatal("reader did not end")
	}
	if !errors.Is(c.Err(), sentinel) {
		t.Fatalf("%v", c.Err())
	}
}

func TestRelayTargetOnlyTrimRound6(t *testing.T) {
	var got struct{ Request relayRefusalRequest }
	data := refusalDispatch(t, refusalFixture(t, "one", "GET", "/prefix/segment/"+strings.Repeat("x", 65536), []string{"Accept: kept"}), relayTestMask{})
	if err := json.Unmarshal(data, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Target != nil || got.Request.HeadersTruncated || fmt.Sprint(got.Request.Headers) != "[[Accept kept]]" {
		t.Fatalf("%+v", got)
	}
}
