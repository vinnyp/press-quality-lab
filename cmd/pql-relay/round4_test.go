package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"io"
	"net/http"
	"testing"
	"time"
)

func awaitValue[T any](t *testing.T, ch <-chan T) T {
	t.Helper()
	select {
	case v := <-ch:
		return v
	case <-time.After(10 * time.Second):
		t.Fatal("channel wait timed out")
	}
	var zero T
	return zero
}

func TestExchangeFrameRawHeaders(t *testing.T) {
	r, w := io.Pipe()
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	defer func() {
		if err := w.Close(); err != nil {
			t.Error(err)
		}
	}()
	s := &session{writer: relaywire.NewWriter(w, 0)}
	raw := []byte("GET /synthetic HTTP/1.1\r\nHost: localhost\r\nX-Test: exact\r\n\r\n")
	done := make(chan error, 1)
	go func() { done <- s.Exchange(relay.Exchange{Invocation: "one", Class: "answered", RawHeaders: raw}) }()
	f, err := relaywire.NewReader(r, 0).Read()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := f.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("%T", f)
	}
	var attr struct {
		RawHeaders []byte `json:"raw_headers"`
	}
	if err := json.Unmarshal(e.Attribution, &attr); err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(attr.RawHeaders, raw) {
		t.Fatal("raw headers changed", attr)
	}
	if err := awaitValue(t, done); err != nil {
		t.Fatal(err)
	}
}

func TestScopedFaultKeepsRelayCommandAlive(t *testing.T) {
	p := startPipe(t, pipeConfig("http://127.0.0.1:1"))
	ready, ok := p.next(t).(*relaywire.Ready)
	if !ok {
		t.Fatal("ready")
	}
	p.open(t, &relaywire.Open{Invocation: "one", Segment: "0123456789abcdef"})
	// Without a verified identity, forwarding is an invocation-scoped fault.
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/0123456789abcdef/items", ready.Port))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, response.Body); err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 503 {
		t.Fatalf("status %d", response.StatusCode)
	}
	p.send(t, &relaywire.Close{Invocation: "one", Segment: "0123456789abcdef"})
	sawFault := false
	for {
		f := p.next(t)
		if fault, ok := f.(*relaywire.Fault); ok {
			if fault.Invocation != "one" {
				t.Fatal(fault)
			}
			sawFault = true
		}
		if closed, ok := f.(*relaywire.Closed); ok {
			if closed.Invocation != "one" || closed.Error == "" || !sawFault {
				t.Fatalf("close %#v fault %v", closed, sawFault)
			}
			break
		}
	}
	p.send(t, &relaywire.Checkpoint{})
	if _, ok := p.next(t).(*relaywire.CheckpointDone); !ok {
		t.Fatal("reported invocation fault prevented checkpoint")
	}
	p.open(t, &relaywire.Open{Invocation: "two", Segment: "fedcba9876543210"})
	p.send(t, &relaywire.Close{Invocation: "two", Segment: "fedcba9876543210"})
	closed, ok := p.next(t).(*relaywire.Closed)
	if !ok || closed.Invocation != "two" || closed.Error != "" {
		t.Fatalf("next close %#v", closed)
	}
	p.send(t, &relaywire.Stop{})
	if err := p.parent.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := p.next(t).(*relaywire.Final); !ok {
		t.Fatal("missing final")
	}
}
