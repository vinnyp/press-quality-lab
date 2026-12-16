package main_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// This controller speaks the production pipe protocol to the companion binary.
// Observations are consumed before returning an acknowledgement to the gateway.
type steeringRelayProcess struct {
	exchanges []relaywire.Exchange
	refusals  []relaywire.Refusal
	stop      func()
	process   *os.Process
	closed    map[string]*relaywire.Closed
	input     io.WriteCloser
	t         *testing.T
	writer    *relaywire.Writer
	frames    chan relaywire.Frame
	errors    chan error
	sink      *steeringObservations
	port      int
}

func startSteeringRelay(t *testing.T, origin string, sink *steeringObservations, credentials []relaywire.Credential) *steeringRelayProcess {
	t.Helper()
	binary := filepath.Join(t.TempDir(), "pql-relay")
	suitebuild.Build(t, "cmd/pql-relay", "", binary)
	ctx, cancel := context.WithCancel(context.Background())
	child := exec.CommandContext(ctx, binary)
	input, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	var stderr bytes.Buffer
	child.Stderr = &stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	p := &steeringRelayProcess{t: t, closed: map[string]*relaywire.Closed{}, input: input, writer: relaywire.NewWriter(input, 1<<20), frames: make(chan relaywire.Frame, 128), errors: make(chan error, 1), sink: sink}
	readDone := make(chan struct{})
	go func() {
		defer close(readDone)
		reader := relaywire.NewReader(output, 1<<20)
		for {
			f, err := reader.Read()
			if err != nil {
				p.errors <- err
				return
			}
			select {
			case p.frames <- f:
			case <-ctx.Done():
				return
			}
		}
	}()
	p.process = child.Process
	p.stop = sync.OnceFunc(func() {
		if err := input.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
		cancel()
		if err := child.Wait(); err != nil {
			var exit *exec.ExitError
			if !errors.As(err, &exit) && !errors.Is(err, context.Canceled) {
				t.Error(err)
			}
		}
		<-readDone
	})
	t.Cleanup(p.stop)
	p.send(&relaywire.Config{Mode: "live", Origin: origin, BasePath: "/api", Prefix: "0123456789abcdef0123456789abcdef", Credentials: credentials, Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(10 * time.Second), MaxHeaderBytes: 65536}})
	ready, ok := p.next().(*relaywire.Ready)
	if !ok {
		t.Fatal("missing relay ready")
	}
	p.port = ready.Port
	p.send(&relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)})
	p.wait(func(f relaywire.Frame) bool {
		r, ok := f.(*relaywire.EngineResult)
		return ok && r.ID == "identity" && r.Handled
	})
	return p
}
func (p *steeringRelayProcess) send(f relaywire.Frame) {
	p.t.Helper()
	if err := p.writer.Write(f); err != nil {
		p.t.Fatal(err)
	}
}
func TestSteeringRelayNextReturnsBufferedFrameBeforeError(t *testing.T) {
	for i := 0; i < 1000; i++ {
		frame := &relaywire.Final{}
		p := &steeringRelayProcess{
			t:      t,
			frames: make(chan relaywire.Frame, 128),
			errors: make(chan error, 1),
		}
		p.frames <- frame
		p.errors <- io.EOF
		if got := p.next(); got != frame {
			t.Fatalf("iteration %d: next returned %v, want buffered final frame", i, got)
		}
		select {
		case err := <-p.errors:
			if err != io.EOF {
				t.Fatalf("iteration %d: error = %v, want EOF", i, err)
			}
		default:
			t.Fatalf("iteration %d: EOF was not preserved", i)
		}
	}
}

func (p *steeringRelayProcess) next() relaywire.Frame {
	p.t.Helper()
	select {
	case f := <-p.frames:
		return f
	case err := <-p.errors:
		select {
		case f := <-p.frames:
			p.errors <- err
			return f
		default:
		}
		p.t.Fatalf("relay read: %v", err)
	case <-time.After(15 * time.Second):
		p.t.Fatal("relay report timeout")
	}
	return nil
}
func (p *steeringRelayProcess) wait(done func(relaywire.Frame) bool) {
	p.t.Helper()
	for {
		f := p.next()
		switch v := f.(type) {
		case *relaywire.Closed:
			p.closed[v.Invocation] = v
		case *relaywire.Exchange:
			p.exchanges = append(p.exchanges, *v)
			var e relay.Exchange
			e.Invocation = v.Invocation
			var attribution struct{ Closed string }
			if err := json.Unmarshal(v.Attribution, &attribution); err != nil {
				p.t.Fatal(err)
			}
			e.Closed = attribution.Closed
			if err := p.sink.Exchange(e); err != nil {
				p.t.Fatal(err)
			}
		case *relaywire.Refusal:
			p.refusals = append(p.refusals, *v)
			var r relay.Refusal
			if err := json.Unmarshal(v.Record, &r); err != nil {
				p.t.Fatal(err)
			}
			if err := p.sink.Refusal(r); err != nil {
				p.t.Fatal(err)
			}
		case *relaywire.Fault:
			p.t.Fatalf("relay fault: %s", v.Cause)
		}
		if done(f) {
			return
		}
	}
}
func (p *steeringRelayProcess) callbacks() pql.SteeringRelay {
	return pql.SteeringRelay{
		OpenReady: func(f relaywire.Open) error {
			f.Acknowledge = "open:" + f.Invocation
			p.send(&f)
			p.wait(func(frame relaywire.Frame) bool {
				r, ok := frame.(*relaywire.EngineResult)
				return ok && r.ID == f.Acknowledge && r.Handled
			})
			return nil
		},
		Close: func(_ context.Context, f relaywire.Close) error {
			p.send(&f)
			return p.waitClosed(f.Invocation)
		},
		BaseURL: func(segment string) string {
			return fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/%s", p.port, segment)
		},
	}
}
func (p *steeringRelayProcess) waitClosed(id string) error {
	if p.closed[id] == nil {
		p.wait(func(f relaywire.Frame) bool { r, ok := f.(*relaywire.Closed); return ok && r.Invocation == id })
	}
	if p.closed[id].Error != "" {
		return fmt.Errorf("close: %s", p.closed[id].Error)
	}
	return nil
}

func steeringGet(t *testing.T, url, credential string) int {
	t.Helper()
	req, err := http.NewRequest("GET", url, nil)
	if err != nil {
		t.Fatal(err)
	}
	if credential != "" {
		req.Header.Set("X-API-Key", credential)
	}
	response, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	return response.StatusCode
}

func TestSteeringRelayBounds(t *testing.T) {
	var forwarded atomic.Int64
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			_, err := io.WriteString(w, "pql-fake-api-identity-1")
			if err != nil {
				t.Error(err)
			}
			return
		}
		forwarded.Add(1)
		_, err := io.WriteString(w, "ok")
		if err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	sink := &steeringObservations{}
	p := startSteeringRelay(t, upstream.URL, sink, nil)
	c := p.callbacks()
	segment := "0123456789abcdef"
	lifetime := relaywire.Open{Invocation: "lifetime", Segment: segment, Server: "subject", Lifetime: true, CallLimit: 2}
	if err := c.OpenReady(lifetime); err != nil {
		t.Fatal(err)
	}
	url := c.BaseURL(segment) + "/items"
	if got := steeringGet(t, url, ""); got != 200 {
		t.Fatalf("start status %d", got)
	}
	for _, limit := range []int{1, 0} {
		id := fmt.Sprintf("call:%d", limit)
		if err := c.OpenReady(relaywire.Open{Invocation: id, Segment: segment, Server: "subject", SteeringTool: true, CallLimit: limit}); err != nil {
			t.Fatal(err)
		}
		for range limit {
			if got := steeringGet(t, url, ""); got != 200 {
				t.Fatalf("tool control status %d", got)
			}
		}
		if got := steeringGet(t, url, ""); got != 409 {
			t.Fatalf("tool cap status %d", got)
		}
		if err := c.Close(context.Background(), relaywire.Close{Invocation: id, Segment: segment}); err != nil {
			t.Fatal(err)
		}
	}
	if got := steeringGet(t, url, ""); got != 200 {
		t.Fatalf("between-call status %d", got)
	}
	if got := steeringGet(t, url, ""); got != 409 {
		t.Fatalf("lifetime cap status %d", got)
	}
	if err := c.Close(context.Background(), relaywire.Close{Invocation: "lifetime", Segment: segment}); err != nil {
		t.Fatal(err)
	}
	if got := steeringGet(t, url, ""); got != 409 {
		t.Fatalf("ended segment status %d", got)
	}
	// Flush the final refusal through the same pipe before inspecting observations.
	p.send(&relaywire.Stop{})
	if err := p.input.Close(); err != nil {
		t.Fatal(err)
	}
	p.wait(func(f relaywire.Frame) bool { _, ok := f.(*relaywire.Final); return ok })
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.exchanges) != 4 || sink.exchanges[1].Invocation != "lifetime" || sink.exchanges[2].Invocation != "call:1" || sink.exchanges[3].Invocation != "lifetime" {
		t.Fatalf("forwarded exchanges %+v", sink.exchanges)
	}
	if got := forwarded.Load(); got != 3 {
		t.Fatalf("upstream received %d requests, want 3", got)
	}
	if len(sink.refusals) != 4 {
		t.Fatalf("refusals %+v", sink.refusals)
	}
	for i, id := range []string{"call:1", "call:0", "lifetime"} {
		r := sink.refusals[i]
		if r.Rule != "LS25" || r.Status != 409 || r.Invocation != id {
			t.Fatalf("cap refusal %+v", r)
		}
	}
	if sink.refusals[3].Rule != "QL34" {
		t.Fatalf("ended refusal %+v", sink.refusals[3])
	}
}

func TestSteeringRelayCloseInflight(t *testing.T) {
	for _, kind := range []string{"lifetime", "tool"} {
		t.Run(kind, func(t *testing.T) {
			arrived, release := make(chan struct{}), make(chan struct{})
			var once sync.Once
			unblock := func() { once.Do(func() { close(release) }) }
			defer unblock()
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path == "/.well-known/pql-fake-api-identity" {
					_, err := io.WriteString(w, "pql-fake-api-identity-1")
					if err != nil {
						t.Error(err)
					}
					return
				}
				if strings.HasSuffix(r.URL.Path, "/held") {
					close(arrived)
					select {
					case <-release:
					case <-r.Context().Done():
						return
					}
				}
				_, err := io.WriteString(w, "ok")
				if err != nil {
					t.Error(err)
				}
			}))
			defer func() { unblock(); upstream.Close() }()
			sink := &steeringObservations{}
			p := startSteeringRelay(t, upstream.URL, sink, nil)
			c := p.callbacks()
			segment := "0123456789abcdef"
			if err := c.OpenReady(relaywire.Open{Invocation: "lifetime", Segment: segment, Server: "subject", Lifetime: true, CallLimit: 1000}); err != nil {
				t.Fatal(err)
			}
			id := "lifetime"
			if kind == "tool" {
				id = "call"
				if err := c.OpenReady(relaywire.Open{Invocation: id, Segment: segment, Server: "subject", SteeringTool: true, CallLimit: 1000}); err != nil {
					t.Fatal(err)
				}
			}
			done := make(chan error, 1)
			go func() {
				response, err := http.Get(c.BaseURL(segment) + "/held")
				if err == nil {
					_, readErr := io.Copy(io.Discard, response.Body)
					err = errors.Join(readErr, response.Body.Close())
				}
				done <- err
			}()
			select {
			case <-arrived:
			case <-time.After(10 * time.Second):
				t.Fatal("upstream request missing")
			}
			p.send(&relaywire.Close{Invocation: id, Segment: segment})
			if kind == "tool" {
				// New requests prove Close restored the parent before the held response ends.
				restored := false
				deadline := time.Now().Add(10 * time.Second)
				for !restored && time.Now().Before(deadline) {
					if got := steeringGet(t, c.BaseURL(segment)+"/probe", ""); got != 200 {
						t.Fatalf("probe status %d", got)
					}
					p.wait(func(f relaywire.Frame) bool {
						e, ok := f.(*relaywire.Exchange)
						if !ok {
							return false
						}
						var request relay.Request
						if err := json.Unmarshal(e.Request, &request); err != nil {
							t.Fatal(err)
						}
						if request.Target == "probe" {
							restored = e.Invocation == "lifetime"
							return true
						}
						return false
					})
				}
				if !restored {
					t.Fatal("tool Close did not restore lifetime")
				}
				unblock()
			}
			if err := p.waitClosed(id); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err != nil && (kind == "tool" || !errors.Is(err, io.EOF)) {
					t.Fatalf("subject response: %v", err)
				}
			case <-time.After(10 * time.Second):
				t.Fatal("subject response did not end")
			}
			found := false
			for _, e := range sink.exchanges {
				if e.Invocation == id {
					found = true
					want := "cut_by_engine"
					if kind == "tool" {
						want = "completed"
					}
					if e.Closed != want {
						t.Fatalf("%s close reports %s, want %s", kind, e.Closed, want)
					}
				}
			}
			if !found {
				t.Fatal("missing held exchange")
			}
			if kind == "tool" {
				if err := c.Close(context.Background(), relaywire.Close{Invocation: "lifetime", Segment: segment}); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestSteeringRelayLifetimeCloseReading(t *testing.T) {
	for _, window := range []string{"lifetime", "call"} {
		t.Run(window, func(t *testing.T) {
			upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/.well-known/pql-fake-api-identity" {
					t.Error("incomplete request forwarded")
				}
				if _, err := io.WriteString(w, "pql-fake-api-identity-1"); err != nil {
					t.Error(err)
				}
			}))
			defer upstream.Close()
			sink := &steeringObservations{}
			p := startSteeringRelay(t, upstream.URL, sink, nil)
			c := p.callbacks()
			segment := "0123456789abcdef"
			if err := c.OpenReady(relaywire.Open{Invocation: "lifetime", Segment: segment, Server: "subject", Lifetime: true, CallLimit: 1}); err != nil {
				t.Fatal(err)
			}
			if window == "call" {
				if err := c.OpenReady(relaywire.Open{Invocation: "call", Segment: segment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
					t.Fatal(err)
				}
			}
			peer, err := net.Dial("tcp", fmt.Sprintf("127.0.0.1:%d", p.port))
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := peer.Close(); err != nil {
					t.Error(err)
				}
			}()
			if err := peer.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(peer, "POST /0123456789abcdef0123456789abcdef/%s/items HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: 100\r\nExpect: 100-continue\r\n\r\n", segment, p.port); err != nil {
				t.Fatal(err)
			}
			// net/http emits Continue at the first body Read, after the handler has
			// registered this request. No timing assumption is needed before Close.
			response, err := http.ReadResponse(bufio.NewReader(peer), nil)
			if err != nil {
				t.Fatal(err)
			}
			if response.StatusCode != 100 {
				t.Fatalf("continue status %d", response.StatusCode)
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			started := time.Now()
			if err := c.Close(context.Background(), relaywire.Close{Invocation: "lifetime", Segment: segment}); err != nil {
				t.Fatal(err)
			}
			// Normal measured Close takes milliseconds; this margin distinguishes
			// cancellation from waiting for the ten-second exchange deadline.
			if time.Since(started) > 2*time.Second {
				t.Fatal("lifetime Close waited for the subject body")
			}
			if len(sink.exchanges) != 1 || len(sink.refusals) != 1 || sink.refusals[0].Invocation != window || !sink.refusals[0].Incomplete || !sink.refusals[0].Truncated {
				t.Fatalf("reading close: exchanges=%+v refusals=%+v", sink.exchanges, sink.refusals)
			}
		})
	}
}
