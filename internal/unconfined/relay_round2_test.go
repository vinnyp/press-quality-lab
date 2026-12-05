package unconfined

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRelayCloseFault(t *testing.T) {
	c, _ := startStub(t, "closefault")
	if err := c.Open(relaywire.Open{Invocation: "one"}); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := c.Close(ctx, relaywire.Close{Invocation: "one"})
	var fault *RelayInvocationFault
	if !errors.As(err, &fault) || fault.Invocation != "one" || fault.Cause != "***********" {
		t.Fatalf("barrier fault: %T %v", err, err)
	}
	if c.Err() != nil {
		t.Fatalf("invocation fault ended relay: %v", c.Err())
	}
}

func TestRelayFaultWatcher(t *testing.T) {
	c, _ := startStub(t, "good")
	err := c.Open(relaywire.Open{Invocation: "one", Stimulus: json.RawMessage(`"` + strings.Repeat("x", int(relaywire.FrameLimit(8))) + `"`)})
	var fault *RelayFault
	if !errors.As(err, &fault) || len(fault.Running) != 1 || fault.Running[0] != "one" {
		t.Fatalf("oversized open: %T %v", err, err)
	}
	select {
	case <-c.ended:
	case <-time.After(5 * time.Second):
		t.Fatal("fault watcher did not end group")
	}
	requireGroupGone(t, c)
}

func TestRelayStopInputDeadline(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	fd := int(w.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	block := make([]byte, 4096)
	for {
		_, err := syscall.Write(fd, block)
		if errors.Is(err, syscall.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 8)}
	if err := c.stopInputMode(true); err != nil {
		t.Fatalf("abort write deadline: %v", err)
	}
	// A close error must survive independently of a benign write failure.
	if err := c.stopInputMode(true); err != nil {
		t.Fatal(err)
	}
}

func TestRelayRefusalFactsAndBounds(t *testing.T) {
	for _, row := range []struct {
		name, invocation, method, target, value string
		wantNull, cut                           bool
	}{
		{name: "keyed", invocation: "one", method: "GET", target: "/prefix/segment/test-secret?q=x", value: "gzip"},
		{name: "nullkey", method: "GET", target: "/prefix/segment/test-secret?q=x", value: "gzip"},
		{name: "wireheaders", invocation: "one", method: "GET", target: "/", value: strings.Repeat("x", 35000)},
		{name: "headerbound", invocation: "one", method: "GET", target: "/", value: strings.Repeat("x", 70000), cut: true},
		{name: "targetbound", invocation: "one", method: "GET", target: "/" + strings.Repeat("x", 70000), value: "gzip"},
		{name: "longmethod", invocation: "one", method: strings.Repeat("A", 65500), target: "/", value: "gzip", wantNull: true, cut: true},
		{name: "html", invocation: "one", method: "GET", target: "/", value: strings.Repeat("<", 12000)},
		{name: "encodingbound", invocation: "one", method: "GET", target: "/", value: strings.Repeat("x", 65500), wantNull: true, cut: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			sink := &relayMemory{}
			c := &RelayClient{sink: sink, masker: relayTestMask{}}
			encoding := row.value
			if row.name == "wireheaders" || row.name == "headerbound" {
				encoding = "gzip"
			}
			refusal := relay.Refusal{Invocation: row.invocation, Rule: "QL29", Status: 400, RawHeaders: []byte("GET / HTTP/1.1\r\nAccept-Encoding: " + row.value + "\r\n"), Request: relay.Request{Method: row.method, Target: row.target, Body: []byte("test-secret"), Headers: map[string][]string{"Accept-Encoding": {row.value}}, OriginalEncoding: []string{encoding}}}
			raw, err := json.Marshal(refusal)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.dispatch(&relaywire.Refusal{Record: raw}); err != nil {
				t.Fatal(err)
			}
			observed := relayFrameAs[*relaywire.Refusal](t, sink.raw[0])
			var original relay.Refusal
			if err := json.Unmarshal(observed.Record, &original); err != nil {
				t.Fatal(err)
			}
			if string(original.Request.Body) != "test-secret" || len(original.RawHeaders) == 0 {
				t.Fatal("Observe lost body or raw headers")
			}
			record := relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record
			if len(record)+1 > 65536 {
				t.Fatalf("record over bound: %d", len(record))
			}
			var got struct {
				Raw     json.RawMessage `json:"raw_headers"`
				Request *struct {
					Body     json.RawMessage
					Target   *string
					Digest   string `json:"target_sha256"`
					Bytes    int    `json:"body_bytes"`
					Cut      bool   `json:"headers_truncated"`
					Encoding struct {
						Original  *string
						Forwarded *string
					} `json:"accept_encoding"`
				}
			}
			if err := json.Unmarshal(record, &got); err != nil {
				t.Fatal(err)
			}
			if len(got.Raw) != 0 {
				t.Fatal("Record retained raw headers")
			}
			if row.wantNull {
				if got.Request != nil {
					t.Fatal("oversized request retained")
				}
				return
			}
			if got.Request == nil {
				t.Fatal("request unnecessarily removed")
			}
			wantDigest := fmt.Sprintf("%x", sha256.Sum256([]byte(strings.ReplaceAll(row.target, "test-secret", "pqlmasked00000001"))))
			if got.Request.Digest != wantDigest || got.Request.Bytes != 11 || len(got.Request.Body) != 0 {
				t.Fatalf("refusal facts: %+v", got.Request)
			}
			if got.Request.Cut != row.cut {
				t.Fatalf("wrong header truncation: %v", got.Request.Cut)
			}
			if row.invocation == "" || row.name == "targetbound" {
				if got.Request.Target != nil {
					t.Fatal("target retained")
				}
			}
			if row.name == "html" && strings.Contains(string(record), `\u003c`) {
				t.Fatal("HTML escaped record")
			}
			wantEncoding := encoding
			if row.invocation == "" {
				wantEncoding = "pqlheader"
			}
			if got.Request.Encoding.Original == nil || *got.Request.Encoding.Original != wantEncoding || got.Request.Encoding.Forwarded != nil {
				t.Fatal("wrong encoding shape")
			}
		})
	}
}

func TestRelayDeclaredRawHeaderFromConfig(t *testing.T) {
	config := relayConfig("good")
	config.Credentials = []relaywire.Credential{{Location: "header", Name: "X-Api-Key"}}
	c, err := startRelay(context.Background(), relayStub(t), config, time.Now(), &relayMemory{}, relayTestMask{}, time.Second)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := c.Abort(); err != nil {
			t.Error(err)
		}
	})
	data, err := json.Marshal([]byte("GET / HTTP/1.1\r\nX-Api-Key: test-secret\r\nOther: private\r\n"))
	if err != nil {
		t.Fatal(err)
	}
	object := map[string]json.RawMessage{"raw_headers": data}
	if err := c.rawHeaderField(object, true); err != nil {
		t.Fatal(err)
	}
	var got []byte
	if err := json.Unmarshal(object["raw_headers"], &got); err != nil {
		t.Fatal(err)
	}
	if string(got) != "X-Api-Key: pqlmasked00000001\r\nOther: pqlheader\r\n" {
		t.Fatalf("declared raw header: %q", got)
	}
}

type relayTimeoutCloseWriter struct {
	file     *os.File
	closeErr error
}

func (w *relayTimeoutCloseWriter) Write(_ []byte) (int, error) {
	w.closeErr = w.file.Close()
	return 0, os.ErrDeadlineExceeded
}
func TestRelayAbortPreservesCloseError(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	writer := &relayTimeoutCloseWriter{file: w}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(writer, 8)}
	err = c.stopInputMode(true)
	if writer.closeErr != nil {
		t.Fatal(writer.closeErr)
	}
	if !errors.Is(err, os.ErrClosed) || errors.Is(err, os.ErrDeadlineExceeded) {
		t.Fatalf("joined close error lost: %v", err)
	}
}

func TestRelayGracefulStopFinishesWrite(t *testing.T) {
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := r.Close(); err != nil {
			t.Error(err)
		}
	}()
	fd := int(w.Fd())
	if err := syscall.SetNonblock(fd, true); err != nil {
		t.Fatal(err)
	}
	for {
		_, err := syscall.Write(fd, make([]byte, 4096))
		if errors.Is(err, syscall.EAGAIN) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
	}
	c := &RelayClient{input: w, writer: relaywire.NewWriter(w, 8)}
	sent := make(chan error, 1)
	go func() { sent <- c.send(&relaywire.Open{Invocation: "one"}) }()
	deadline := time.Now().Add(time.Second)
	for c.writeMu.TryLock() {
		c.writeMu.Unlock()
		if time.Now().After(deadline) {
			t.Fatal("sender did not start")
		}
		time.Sleep(time.Millisecond)
	}
	drained := make(chan error, 1)
	go func() { time.Sleep(20 * time.Millisecond); _, err := io.Copy(io.Discard, r); drained <- err }()
	stopErr := c.stopInput()
	if err := <-sent; err != nil {
		t.Errorf("graceful stop interrupted frame: %v", err)
	}
	if stopErr != nil {
		t.Error(stopErr)
	}
	if err := <-drained; err != nil {
		t.Error(err)
	}
}

func TestRelayRefusalHeaderOrder(t *testing.T) {
	sink := &relayMemory{}
	c := &RelayClient{sink: sink, masker: relayTestMask{}}
	refusal := relay.Refusal{Invocation: "one", Rule: "QL29", Status: 400, Request: relay.Request{Method: "GET", Target: "/" + strings.Repeat("t", 30000), Headers: map[string][]string{"A": {strings.Repeat("a", 20000)}, "Z": {strings.Repeat("z", 20000)}}}}
	data, err := json.Marshal(refusal)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.dispatch(&relaywire.Refusal{Record: data}); err != nil {
		t.Fatal(err)
	}
	var got struct {
		Request struct {
			Target  *string
			Headers map[string][]string
			Cut     bool `json:"headers_truncated"`
		}
	}
	if err := json.Unmarshal(relayFrameAs[*relaywire.Refusal](t, sink.recorded[0]).Record, &got); err != nil {
		t.Fatal(err)
	}
	if got.Request.Target == nil || len(*got.Request.Target) != 30001 || len(got.Request.Headers["A"]) != 1 || len(got.Request.Headers["Z"]) != 0 || !got.Request.Cut {
		t.Fatal("wrong target/header degradation order")
	}
}
