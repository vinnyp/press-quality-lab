package relay

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func steeringRelay(t *testing.T, transport roundTrip) (*Handler, *observations) {
	t.Helper()
	sink := &observations{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, transport, sink, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Stop(); err != nil {
			t.Error(err)
		}
	})
	if err := h.Open(Invocation{ID: "lifetime", Segment: testSegment, Server: "subject", Lifetime: true, CallLimit: 2}); err != nil {
		t.Fatal(err)
	}
	return h, sink
}

func TestRelayWindowClose(t *testing.T) {
	t.Run("tool_returns_to_lifetime", func(t *testing.T) {
		h, sink := steeringRelay(t, answer)
		base := "/" + testPrefix + "/" + testSegment + "/items"
		if got := request(h, base).Code; got != 200 {
			t.Fatalf("start status %d", got)
		}
		if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
			t.Fatal(err)
		}
		if got := request(h, base).Code; got != 200 {
			t.Fatalf("tool status %d", got)
		}
		if got := request(h, base).Code; got != 409 {
			t.Fatalf("tool cap status %d", got)
		}
		if err := h.Close("call", testSegment); err != nil {
			t.Fatal(err)
		}
		if got := request(h, base).Code; got != 200 {
			t.Fatalf("between-call status %d", got)
		}
		if got := request(h, base).Code; got != 409 {
			t.Fatalf("lifetime cap status %d", got)
		}
		if err := h.Close("lifetime", testSegment); err != nil {
			t.Fatal(err)
		}
		if got := request(h, base).Code; got != 409 {
			t.Fatalf("ended segment status %d", got)
		}
		sink.mu.Lock()
		defer sink.mu.Unlock()
		if len(sink.ex) != 3 || sink.ex[0].Invocation != "lifetime" || sink.ex[1].Invocation != "call" || sink.ex[2].Invocation != "lifetime" {
			t.Fatalf("attribution: %+v", sink.ex)
		}
		if len(sink.ref) != 3 || sink.ref[0].Invocation != "call" || sink.ref[0].Rule != "LS25" || sink.ref[1].Invocation != "lifetime" || sink.ref[1].Rule != "LS25" || sink.ref[2].Rule != "QL34" {
			t.Fatalf("refusals: %+v", sink.ref)
		}
	})
	t.Run("lifetime_cancels_inflight", func(t *testing.T) {
		arrived := make(chan struct{})
		h, sink := steeringRelay(t, func(r *http.Request) (*http.Response, error) {
			close(arrived)
			select {
			case <-r.Context().Done():
				return nil, r.Context().Err()
			case <-time.After(100 * time.Millisecond):
				return okResponse(r), nil
			}
		})
		done := make(chan struct{})
		go func() { defer close(done); request(h, "/"+testPrefix+"/"+testSegment+"/items") }()
		<-arrived
		if err := h.Close("lifetime", testSegment); err != nil {
			t.Fatal(err)
		}
		<-done
		sink.mu.Lock()
		defer sink.mu.Unlock()
		if len(sink.ex) != 1 || sink.ex[0].Invocation != "lifetime" || sink.ex[0].Closed != "cut_by_engine" {
			t.Fatalf("close reports: %+v", sink.ex)
		}
	})
	t.Run("tool_preserves_inflight", func(t *testing.T) {
		arrived, release := make(chan struct{}), make(chan struct{})
		h, sink := steeringRelay(t, func(r *http.Request) (*http.Response, error) {
			close(arrived)
			select {
			case <-release:
				return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("done"))}, nil
			case <-r.Context().Done():
				return nil, context.Canceled
			}
		})
		if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
			t.Fatal(err)
		}
		done := make(chan struct{})
		go func() { defer close(done); request(h, "/"+testPrefix+"/"+testSegment+"/items") }()
		<-arrived
		closing := make(chan error, 1)
		go func() { closing <- h.Close("call", testSegment) }()
		// Synchronize on attribution returning to the lifetime, before releasing the response.
		deadline := time.NewTimer(10 * time.Second)
		defer deadline.Stop()
		tick := time.NewTicker(time.Millisecond)
		defer tick.Stop()
	waiting:
		for {
			h.mu.Lock()
			restored := h.segments[testSegment].inv.ID == "lifetime"
			h.mu.Unlock()
			if restored {
				break
			}
			select {
			case <-tick.C:
			case <-deadline.C:
				t.Error("tool attribution did not close")
				break waiting
			}
		}
		close(release)
		if err := <-closing; err != nil {
			t.Fatal(err)
		}
		<-done
		sink.mu.Lock()
		defer sink.mu.Unlock()
		if len(sink.ex) != 1 || sink.ex[0].Invocation != "call" || sink.ex[0].Closed != "completed" {
			t.Fatalf("tool close reports: %+v", sink.ex)
		}
	})
}

func TestRelayLifetimeCloseReading(t *testing.T) {
	for _, window := range []string{"lifetime", "call"} {
		t.Run(window, func(t *testing.T) {
			h, sink := steeringRelay(t, answer)
			if window == "call" {
				if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
					t.Fatal(err)
				}
			}
			arrived := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				r.Host = "127.0.0.1:1234"
				r.Body = &steeringReadNotify{ReadCloser: r.Body, read: arrived}
				h.serveHTTP(w, r, nil)
			}))
			defer server.Close()
			peer, err := net.Dial("tcp", server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := peer.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
					t.Error(err)
				}
			}()
			if err := peer.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := fmt.Fprintf(peer, "POST /%s/%s/items HTTP/1.1\r\nHost: 127.0.0.1:1234\r\nContent-Length: 100\r\n\r\nabc", testPrefix, testSegment); err != nil {
				t.Fatal(err)
			}
			<-arrived
			bodyReleased := make(chan struct{})
			fallback := time.AfterFunc(time.Second, func() {
				if err := peer.Close(); err != nil {
					t.Error(err)
				}
				close(bodyReleased)
			})
			defer fallback.Stop()
			if err := h.Close("lifetime", testSegment); err != nil {
				t.Fatal(err)
			}
			if !fallback.Stop() {
				<-bodyReleased
				t.Error("lifetime Close waited for the subject body")
			}
			sink.mu.Lock()
			defer sink.mu.Unlock()
			if len(sink.ex) != 0 || len(sink.ref) != 1 || !sink.ref[0].Incomplete || !sink.ref[0].Truncated || sink.ref[0].Invocation != window || string(sink.ref[0].Request.Body) != "abc" {
				t.Fatalf("reading close: exchanges=%+v refusals=%+v", sink.ex, sink.ref)
			}
		})
	}
}

type steeringReadNotify struct {
	io.ReadCloser
	read chan struct{}
	once sync.Once
}

func (r *steeringReadNotify) Read(p []byte) (int, error) {
	n, err := r.ReadCloser.Read(p)
	if n > 0 {
		r.once.Do(func() { close(r.read) })
	}
	return n, err
}

func TestSteeringToolRequiresLifetime(t *testing.T) {
	for _, name := range []string{"wrong_server", "nested_call", "ended_lifetime", "no_lifetime"} {
		t.Run(name, func(t *testing.T) {
			h, _ := steeringRelay(t, answer)
			call := Invocation{ID: "control", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}
			if err := h.Open(call); err != nil {
				t.Fatal(err)
			}
			if err := h.Close("control", testSegment); err != nil {
				t.Fatal(err)
			}
			call.ID = "refused"
			switch name {
			case "wrong_server":
				call.Server = "other_subject"
			case "nested_call":
				active := call
				active.ID = "active"
				if err := h.Open(active); err != nil {
					t.Fatal(err)
				}
			case "ended_lifetime":
				if err := h.Close("lifetime", testSegment); err != nil {
					t.Fatal(err)
				}
			case "no_lifetime":
				call.Segment = "abcdef0123456789"
			}
			if err := h.Open(call); err == nil || !strings.Contains(err.Error(), "requires active lifetime of same server") {
				t.Fatalf("%s open = %v", name, err)
			}
		})
	}
}

func TestSteeringNullCallsForwardsNothing(t *testing.T) {
	h, sink := steeringRelay(t, answer)
	if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 0}); err != nil {
		t.Fatal(err)
	}
	if got := request(h, "/"+testPrefix+"/"+testSegment+"/items").Code; got != 409 {
		t.Fatalf("zero-cap status %d", got)
	}
	if err := h.Close("call", testSegment); err != nil {
		t.Fatal(err)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.ex) != 0 || len(sink.ref) != 1 || sink.ref[0].Invocation != "call" {
		t.Fatalf("zero-cap reports: %+v %+v", sink.ex, sink.ref)
	}
}

func TestSteeringRunningWindows(t *testing.T) {
	h, sink := steeringRelay(t, answer)
	if err := h.Open(Invocation{ID: "call", Segment: testSegment, Server: "subject", SteeringTool: true, CallLimit: 1}); err != nil {
		t.Fatal(err)
	}
	if got := request(h, "/"+testPrefix+"/abcdef0123456789/items").Code; got != 400 {
		t.Fatalf("unknown-segment status %d", got)
	}
	sink.mu.Lock()
	defer sink.mu.Unlock()
	if len(sink.ref) != 1 || strings.Join(sink.ref[0].Running, ",") != "call,lifetime" {
		t.Fatalf("running windows %+v", sink.ref)
	}
}
