package main

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestConfigReadyAndEOF(t *testing.T) {
	input, parent := io.Pipe()
	output, child := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- run(input, child) }()
	defer func() {
		if err := parent.Close(); err != nil {
			t.Error(err)
		}
		frame, err := relaywire.NewReader(output, 1024).Read()
		if err != nil {
			t.Error(err)
		} else if _, ok := frame.(*relaywire.Final); !ok {
			t.Errorf("expected final, got %T", frame)
		}
		if err := output.Close(); err != nil {
			t.Error(err)
		}
		if err := awaitValue(t, done); err != nil {
			t.Error(err)
		}
		if err := input.Close(); err != nil {
			t.Error(err)
		}
		if err := child.Close(); err != nil {
			t.Error(err)
		}
	}()
	config := &relaywire.Config{Mode: "live", Prefix: "0123456789abcdef0123456789abcdef", Origin: "https://example.invalid", Bounds: relaywire.Bounds{ExchangeBytes: 1024, ExchangeNanoseconds: 1000000000, MaxHeaderBytes: 4096}}
	if err := relaywire.NewWriter(parent, 0).Write(config); err != nil {
		t.Fatal(err)
	}
	frame, err := relaywire.NewReader(output, 1024).Read()
	if err != nil {
		t.Fatal(err)
	}
	ready, ok := frame.(*relaywire.Ready)
	if !ok || ready.Port < 1 || ready.Port > 65535 {
		t.Fatalf("invalid ready: %#v", frame)
	}
}

func TestSegmentFramesAndBarrier(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			if _, err := io.WriteString(w, "pql-fake-api-identity-1"); err != nil {
				t.Error(err)
			}
			return
		}
		w.WriteHeader(200)
		if _, err := w.Write([]byte("ok")); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	input, parent := io.Pipe()
	output, child := io.Pipe()
	done := make(chan error, 1)
	go func() { done <- run(input, child) }()
	frames := make(chan relaywire.Frame, 32)
	readDone := make(chan error, 1)
	go func() {
		reader := relaywire.NewReader(output, 1024)
		for {
			f, err := reader.Read()
			if err != nil {
				readDone <- err
				return
			}
			select {
			case frames <- f:
			case <-time.After(10 * time.Second):
				t.Error("frame consumer stalled")
				return
			}
			if _, ok := f.(*relaywire.Final); ok {
				readDone <- nil
				return
			}
		}
	}()
	writer := relaywire.NewWriter(parent, 1024)
	send := func(f relaywire.Frame) {
		t.Helper()
		if err := writer.Write(f); err != nil {
			t.Fatal(err)
		}
	}
	send(&relaywire.Config{Mode: "live", Origin: upstream.URL, BasePath: "/v1", Prefix: "0123456789abcdef0123456789abcdef", Bounds: relaywire.Bounds{ExchangeBytes: 1024, ExchangeNanoseconds: int64(time.Second), MaxHeaderBytes: 4096}})
	ready, ok := (awaitValue(t, frames)).(*relaywire.Ready)
	if !ok {
		t.Fatal("not ready")
	}
	send(&relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)})
	for {
		if f, ok := (awaitValue(t, frames)).(*relaywire.EngineResult); ok {
			if !f.Handled {
				t.Fatal(f)
			}
			break
		}
	}
	send(&relaywire.Open{Invocation: "one", Segment: "0123456789abcdef", Acknowledge: "opened_one"})
	reply, ok := awaitValue(t, frames).(*relaywire.EngineResult)
	if !ok || reply.ID != "opened_one" || !reply.Handled {
		t.Fatalf("open acknowledgement %+v", reply)
	}
	response, err := http.Get(fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/0123456789abcdef/items", ready.Port))
	if err != nil {
		t.Fatal(err)
	}
	body, err := io.ReadAll(response.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := response.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if response.StatusCode != 200 || string(body) != "ok" {
		t.Fatalf("response %d %q", response.StatusCode, body)
	}
	send(&relaywire.Close{Invocation: "one", Segment: "0123456789abcdef"})
	for _, kind := range []string{"open", "call", "close", "exchange", "closed"} {
		f := awaitValue(t, frames)
		switch kind {
		case "open":
			if _, ok := f.(*relaywire.ExchangeOpen); !ok {
				t.Fatalf("open %T", f)
			}
		case "call":
			if f, ok := f.(*relaywire.Call); !ok || f.Invocation != "one" {
				t.Fatalf("call %#v", f)
			}
		case "exchange":
			e, ok := f.(*relaywire.Exchange)
			if !ok || e.Class != "answered" || e.Invocation != "one" {
				t.Fatalf("exchange %#v", f)
			}
		case "close":
			if _, ok := f.(*relaywire.ExchangeClose); !ok {
				t.Fatalf("close %T", f)
			}
		case "closed":
			if _, ok := f.(*relaywire.Closed); !ok {
				t.Fatalf("barrier %T", f)
			}
		}
	}
	send(&relaywire.Stop{})
	if err := parent.Close(); err != nil {
		t.Fatal(err)
	}
	if _, ok := (awaitValue(t, frames)).(*relaywire.Final); !ok {
		t.Fatal("final missing")
	}
	if err := awaitValue(t, readDone); err != nil {
		t.Fatal(err)
	}
	if err := awaitValue(t, done); err != nil {
		t.Fatal(err)
	}
	for _, closer := range []io.Closer{input, output, child} {
		if err := closer.Close(); err != nil {
			t.Error(err)
		}
	}
}
