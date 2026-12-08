package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type pipeRun struct {
	writer       *relaywire.Writer
	parent       *io.PipeWriter
	frames       chan relaywire.Frame
	done         chan error
	allowedError string
	waitingOpen  func()
}

func startPipe(t *testing.T, config *relaywire.Config) *pipeRun {
	t.Helper()
	return startPipeInput(t, config, func(r io.Reader) io.Reader { return r })
}
func startPipeInput(t *testing.T, config *relaywire.Config, wrap func(io.Reader) io.Reader) *pipeRun {
	t.Helper()
	input, parent := io.Pipe()
	output, child := io.Pipe()
	p := &pipeRun{writer: relaywire.NewWriter(parent, config.Bounds.ExchangeBytes), parent: parent, frames: make(chan relaywire.Frame, 10000), done: make(chan error, 1)}
	go func() {
		err := run(wrap(input), child)
		if closeErr := input.Close(); closeErr != nil {
			err = errors.Join(err, closeErr)
		}
		p.done <- err
		if closeErr := child.Close(); closeErr != nil {
			return
		}
	}()
	go func() {
		defer close(p.frames)
		reader := relaywire.NewReader(output, config.Bounds.ExchangeBytes)
		for {
			f, err := reader.Read()
			if err != nil {
				return
			}
			select {
			case p.frames <- f:
			case <-time.After(10 * time.Second):
				t.Error("frame consumer stalled")
				return
			}
		}
	}()
	t.Cleanup(func() {
		if err := parent.Close(); err != nil {
			t.Error(err)
		}
		select {
		case err := <-p.done:
			if (err == nil && p.allowedError != "") || (err != nil && err.Error() != p.allowedError) {
				t.Error(err)
			}
		case <-time.After(3 * time.Second):
			t.Error("run did not finish")
		}
		for _, c := range []io.Closer{input, output} {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		}
	})
	p.send(t, config)
	return p
}
func (p *pipeRun) send(t *testing.T, f relaywire.Frame) {
	t.Helper()
	done := make(chan error, 1)
	go func() { done <- p.writer.Write(f) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		if err := p.parent.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal("control write timeout")
	}
}
func (p *pipeRun) next(t *testing.T) relaywire.Frame {
	t.Helper()
	select {
	case f := <-p.frames:
		if f == nil {
			t.Fatal("pipe ended")
		}
		return f
	case <-time.After(3 * time.Second):
		t.Fatal("frame timeout")
	}
	return nil
}
func pipeConfig(origin string) *relaywire.Config {
	return &relaywire.Config{Mode: "live", Origin: origin, Prefix: "0123456789abcdef0123456789abcdef", Bounds: relaywire.Bounds{ExchangeBytes: 1024, ExchangeNanoseconds: int64(time.Second), MaxHeaderBytes: 4096}}
}
func TestEngineFramesIdentityAndEnumeration(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		body := "ok"
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			body = "pql-fake-api-identity-1"
		}
		if _, err := io.WriteString(w, body); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	p := startPipe(t, pipeConfig(upstream.URL))
	if _, ok := p.next(t).(*relaywire.Ready); !ok {
		t.Fatal("ready")
	}
	p.send(t, &relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)})
	for {
		if result, ok := p.next(t).(*relaywire.EngineResult); ok {
			if !result.Handled || result.ID != "identity" {
				t.Fatal(result)
			}
			break
		}
	}
	p.open(t, &relaywire.Open{Invocation: "enumeration", Segment: "0123456789abcdef", Engine: true})
	p.send(t, &relaywire.EngineRequest{ID: "enum", Request: json.RawMessage(`{"segment":"0123456789abcdef","request":{"method":"GET","target":"items"}}`)})
	p.send(t, &relaywire.Close{Invocation: "enumeration", Segment: "0123456789abcdef"})
	exchanged, ended, closed := false, false, false
	for !closed || !ended {
		switch f := p.next(t).(type) {
		case *relaywire.Exchange:
			if f.Invocation != "enumeration" || f.Class != "answered" {
				t.Fatal(f)
			}
			exchanged = true
		case *relaywire.EngineResult:
			if !f.Handled {
				t.Fatal(f)
			}
			ended = true
		case *relaywire.Closed:
			if !exchanged {
				t.Fatal("closed before exchange")
			}
			closed = true
		}
	}
	if calls != 2 {
		t.Fatal(calls)
	}
}
func TestClosingThousandsOfSegments(t *testing.T) {
	p := startPipe(t, pipeConfig("https://example.invalid"))
	p.next(t)
	for i := range 1200 {
		seg := fmt.Sprintf("%016x", i)
		id := fmt.Sprint(i)
		p.send(t, &relaywire.Open{Invocation: id, Segment: seg})
		p.send(t, &relaywire.Close{Invocation: id, Segment: seg})
	}
	for range 1200 {
		if _, ok := p.next(t).(*relaywire.Closed); !ok {
			t.Fatal("closed")
		}
	}
}
func TestSessionPlaybackAndSnakeCase(t *testing.T) {
	var b bytes.Buffer
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s := &session{writer: relaywire.NewWriter(&b, 1024), waiting: map[string]chan *relaywire.Playback{}, ctx: ctx}
	ch := make(chan *relaywire.Playback, 1)
	s.waiting["one"] = ch
	for _, id := range []string{"unknown", "one", "one"} {
		if err := s.playback(&relaywire.Playback{ID: id, Unmatched: true}); err != nil {
			t.Fatal(err)
		}
	}
	if s.dropped != 2 || !awaitValue(t, ch).Unmatched {
		t.Fatal(s.dropped)
	}
	if err := s.Exchange(relay.Exchange{Invocation: "one", Closed: "completed", Own: 23}); err != nil {
		t.Fatal(err)
	}
	if err := s.Refusal(relay.Refusal{Invocation: "one", Rule: "QL34", Status: 409}); err != nil {
		t.Fatal(err)
	}
	if err := s.Fault("one", "sink failed"); err != nil {
		t.Fatal(err)
	}
	reader := relaywire.NewReader(&b, 1024)
	f, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	exchange, ok := f.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("exchange %T", f)
	}
	if string(exchange.Timing) != `{"start":0,"end":0,"own":23}` {
		t.Fatal(string(exchange.Timing))
	}
	f, err = reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	refusal, ok := f.(*relaywire.Refusal)
	if !ok {
		t.Fatalf("refusal %T", f)
	}
	if !bytes.Contains(refusal.Record, []byte(`"invocation":"one"`)) || bytes.Contains(refusal.Record, []byte(`"Invocation"`)) {
		t.Fatal(f)
	}
	f, err = reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	fault, ok := f.(*relaywire.Fault)
	if !ok {
		t.Fatalf("fault %T", f)
	}
	if fault.Invocation != "one" {
		t.Fatal(f)
	}
}
func TestRejectInvalidExchangeBytes(t *testing.T) {
	for _, bound := range []uint32{0, 8<<20 + 1} {
		var input bytes.Buffer
		c := pipeConfig("https://example.invalid")
		c.Bounds.ExchangeBytes = bound
		if err := relaywire.NewWriter(&input, 0).Write(c); err != nil {
			t.Fatal(err)
		}
		err := run(&input, io.Discard)
		if err == nil || err.Error() != "invalid exchange_bytes" {
			t.Fatal(err)
		}
	}
}
func TestOversizeObservationDegrades(t *testing.T) {
	var b bytes.Buffer
	s := &session{writer: relaywire.NewWriter(&b, 4)}
	err := s.Exchange(relay.Exchange{Invocation: "one", Class: "answered", Closed: "completed", Request: relay.Request{Headers: http.Header{"X-Large": {strings.Repeat("\x00", 600000)}}}, Response: &relay.Response{Status: 200, Body: []byte("ok"), BodyBytes: 2}})
	if err != nil {
		t.Fatal(err)
	}
	f, err := relaywire.NewReader(&b, 4).Read()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := f.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("exchange %T", f)
	}
	if !bytes.Contains(e.Attribution, []byte(`"closed":"bound"`)) || !bytes.Contains(e.Attribution, []byte(`"cause":"exchange_bound"`)) {
		t.Fatal(string(e.Attribution))
	}
}

func TestWireBarrierWhileUpstreamHeld(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			if _, err := io.WriteString(w, "pql-fake-api-identity-1"); err != nil {
				t.Error(err)
			}
			return
		}
		close(entered)
		awaitValue(t, release)
		if _, err := io.WriteString(w, "ok"); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	p := startPipe(t, pipeConfig(upstream.URL))
	ready, ok := p.next(t).(*relaywire.Ready)
	if !ok {
		t.Fatal("ready")
	}
	identifyPipe(t, p)
	p.open(t, &relaywire.Open{Invocation: "tool", Segment: "0123456789abcdef", Server: "server", Tool: true})
	// The next command is read only after Open has been applied.
	identifyPipe(t, p)
	fetched := make(chan error, 1)
	go func() {
		r, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/0123456789abcdef/items", ready.Port))
		if err == nil {
			_, err = io.Copy(io.Discard, r.Body)
			err = errors.Join(err, r.Body.Close())
		}
		fetched <- err
	}()
	awaitValue(t, entered)
	if _, ok := p.next(t).(*relaywire.ExchangeOpen); !ok {
		t.Fatal("open")
	}
	if call, ok := p.next(t).(*relaywire.Call); !ok || call.Invocation != "tool" {
		t.Fatal("inflight call missing")
	}
	p.send(t, &relaywire.Close{Invocation: "tool", Segment: "0123456789abcdef"})
	select {
	case f := <-p.frames:
		t.Fatalf("frame before upstream released: %T", f)
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	if err := awaitValue(t, fetched); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.next(t).(*relaywire.ExchangeClose); !ok {
		t.Fatal("exchange_close")
	}
	if _, ok := p.next(t).(*relaywire.Exchange); !ok {
		t.Fatal("exchange")
	}
	if _, ok := p.next(t).(*relaywire.Closed); !ok {
		t.Fatal("closed")
	}
}
func TestMatchPlaybackWireRoundTrip(t *testing.T) {
	c := pipeConfig("https://example.invalid")
	c.Mode = "replay"
	p := startPipe(t, c)
	p.next(t)
	p.open(t, &relaywire.Open{Invocation: "enum", Segment: "0123456789abcdef", Engine: true})
	p.send(t, &relaywire.EngineRequest{ID: "request", Request: json.RawMessage(`{"segment":"0123456789abcdef","request":{"method":"GET","target":"items"}}`)})
	var match *relaywire.Match
	for match == nil {
		f := p.next(t)
		if m, ok := f.(*relaywire.Match); ok {
			match = m
		}
	}
	if match.Invocation != "enum" || !bytes.Contains(match.Request, []byte(`"target":"items"`)) {
		t.Fatal(match)
	}
	p.send(t, &relaywire.Playback{ID: "unknown", Unmatched: true})
	response := json.RawMessage(`{"status":200,"class":"answered","headers":{},"body":"b2s="}`)
	p.send(t, &relaywire.Playback{ID: match.ID, Response: response})
	ended := false
	for !ended {
		switch f := p.next(t).(type) {
		case *relaywire.Exchange:
			if f.Class != "answered" || !bytes.Contains(f.Response, []byte(`"body":"b2s="`)) {
				t.Fatal(f)
			}
		case *relaywire.EngineResult:
			if !f.Handled {
				t.Fatal(f)
			}
			ended = true
		}
	}
	p.send(t, &relaywire.Playback{ID: match.ID, Response: response})
	p.send(t, &relaywire.Close{Invocation: "enum", Segment: "0123456789abcdef"})
	for {
		if _, ok := p.next(t).(*relaywire.Closed); ok {
			break
		}
	}
}

func TestConfigCredentialAndPacingFrames(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			if _, err := io.WriteString(w, "pql-fake-api-identity-1"); err != nil {
				t.Error(err)
			}
			return
		}
		w.Header().Set("Session", "pql-synthetic-session")
		w.WriteHeader(403)
	}))
	defer upstream.Close()
	c := pipeConfig(upstream.URL)
	c.PacingNanoseconds = int64(100 * time.Millisecond)
	c.ResponseHeaders = []string{"Session"}
	c.Credentials = []relaywire.Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}, BadValues: []string{"pql-synthetic-bad"}}}
	p := startPipe(t, c)
	p.next(t)
	identifyPipe(t, p)
	p.open(t, &relaywire.Open{Invocation: "enum", Segment: "0123456789abcdef", Given: true, Engine: true})
	for i, value := range []string{"pql-synthetic-bad", "pql-synthetic-session"} {
		data, err := json.Marshal(map[string]any{"segment": "0123456789abcdef", "request": relay.Request{Method: "GET", Target: "items", Headers: http.Header{"X-Key": {value}}}})
		if err != nil {
			t.Fatal(err)
		}
		p.send(t, &relaywire.EngineRequest{ID: fmt.Sprint(i), Request: data})
		var exchange *relaywire.Exchange
		finished := false
		for !finished {
			switch f := p.next(t).(type) {
			case *relaywire.Exchange:
				exchange = f
			case *relaywire.EngineResult:
				if !f.Handled {
					t.Fatal(f)
				}
				finished = true
			}
		}
		if exchange == nil {
			t.Fatal("missing exchange")
		}
		want := `"state":"canary_bad_key"`
		class := "answered"
		if i == 1 {
			want = `"state":"derived"`
			class = "remote-refused"
		}
		if exchange.Class != class || !bytes.Contains(exchange.Attribution, []byte(want)) {
			t.Fatal(exchange)
		}
		if i == 1 {
			var timing struct {
				Own int64 `json:"own"`
			}
			if err := json.Unmarshal(exchange.Timing, &timing); err != nil {
				t.Fatal(err)
			}
			if timing.Own < int64(50*time.Millisecond) {
				t.Fatal(timing)
			}
		}
	}
}

func identifyPipe(t *testing.T, p *pipeRun) {
	t.Helper()
	p.send(t, &relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)})
	for {
		if f, ok := p.next(t).(*relaywire.EngineResult); ok {
			if !f.Handled {
				t.Fatal(f)
			}
			return
		}
	}
}

func (p *pipeRun) open(t *testing.T, f *relaywire.Open) {
	t.Helper()
	f.Acknowledge = "opened_" + f.Invocation
	p.send(t, f)
	if p.waitingOpen != nil {
		p.waitingOpen()
	}
	reply, ok := p.next(t).(*relaywire.EngineResult)
	if !ok || reply.ID != f.Acknowledge || !reply.Handled {
		t.Fatalf("open acknowledgement %+v", reply)
	}
}
