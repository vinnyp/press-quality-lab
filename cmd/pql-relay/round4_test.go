package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"io"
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
