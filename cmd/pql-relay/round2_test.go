package main

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestBoundObservationFallbackClearsRequest(t *testing.T) {
	var b bytes.Buffer
	s := &session{writer: relaywire.NewWriter(&b, 4)}
	large := strings.Repeat("<", 600000)
	err := s.Exchange(relay.Exchange{RawHeaders: []byte(large), Invocation: "one", Class: "injected", Closed: "bound", Request: relay.Request{Method: "POST", Target: large, Headers: http.Header{"X-Large": {large}}, OriginalEncoding: []string{large}, ForwardedEncoding: "gzip, identity", Body: []byte("pql-synthetic-key")}, OriginalLocation: large, RewrittenLocation: large, TransportCause: large})
	if err != nil {
		t.Fatal(err)
	}
	f, err := relaywire.NewReader(&b, 4).Read()
	if err != nil {
		t.Fatal(err)
	}
	e, ok := f.(*relaywire.Exchange)
	if !ok {
		t.Fatalf("frame %T", f)
	}
	var req relay.Request
	if err := json.Unmarshal(e.Request, &req); err != nil {
		t.Fatal(err)
	}
	var attr struct {
		RawHeaders        []byte `json:"raw_headers"`
		RequestTruncated  bool   `json:"request_truncated"`
		Closed, Cause     string
		OriginalLocation  string `json:"original_location"`
		RewrittenLocation string `json:"rewritten_location"`
		TransportCause    string `json:"transport_cause"`
	}
	if err := json.Unmarshal(e.Attribution, &attr); err != nil {
		t.Fatal(err)
	}
	if attr.RawHeaders != nil || !attr.RequestTruncated || attr.Closed != "bound" || attr.Cause != "exchange_bound" || req.Method != "POST" || req.Target != "" || req.Headers != nil || req.Body != nil || req.OriginalEncoding != nil || req.ForwardedEncoding != "" || attr.OriginalLocation != "" || attr.RewrittenLocation != "" || attr.TransportCause != "" {
		t.Fatal(req, attr)
	}
}
func TestFinalReportsDroppedPlaybacksAndUnreadableHeaders(t *testing.T) {
	p := startPipe(t, pipeConfig("https://upstream.invalid"))
	ready, ok := p.next(t).(*relaywire.Ready)
	if !ok {
		t.Fatal("ready")
	}
	p.send(t, &relaywire.Playback{ID: "unknown", Unmatched: true})
	c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", ready.Port), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
		t.Fatal(err)
	}
	// The parser cannot receive this section within one MiB; the final counter
	// must retain it even though no refusal can be formed.
	if _, err := io.WriteString(c, "GET / HTTP/1.1\r\nHost: localhost\r\nX-Large: "+strings.Repeat("x", 1<<20)+"\r\n\r\n"); err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, syscall.ECONNRESET) && !errors.Is(err, syscall.EPIPE) {
		t.Fatal(err)
	}
	if _, err := io.Copy(io.Discard, c); err != nil {
		var ne net.Error
		if !errors.As(err, &ne) || ne.Timeout() {
			t.Fatal(err)
		}
	}
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	p.send(t, &relaywire.Stop{})
	if err := p.parent.Close(); err != nil {
		t.Fatal(err)
	}
	f, ok := p.next(t).(*relaywire.Final)
	if !ok || f.DroppedPlaybacks != 1 || f.UnreadableHeaders != 1 {
		t.Fatalf("final %#v", f)
	}
}
func TestStopAndEOFWithTricklingStraggler(t *testing.T) {
	for _, ending := range []string{"stop", "eof"} {
		t.Run(ending, func(t *testing.T) {
			config := pipeConfig("https://upstream.invalid")
			config.Bounds.ExchangeNanoseconds = int64(30 * time.Second)
			p := startPipe(t, config)
			ready, ok := p.next(t).(*relaywire.Ready)
			if !ok {
				t.Fatal("ready")
			}
			p.open(t, &relaywire.Open{Invocation: "one", Segment: "0123456789abcdef", Discovery: true})
			c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", ready.Port), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			if _, err := io.WriteString(c, fmt.Sprintf("POST /unregistered HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nContent-Length: 100\r\nExpect: 100-continue\r\n\r\n", ready.Port)); err != nil {
				t.Fatal(err)
			}
			status := make([]byte, len("HTTP/1.1 100 Continue\r\n\r\n"))
			if _, err := io.ReadFull(c, status); err != nil {
				t.Fatal(err)
			}
			if string(status) != "HTTP/1.1 100 Continue\r\n\r\n" {
				t.Fatalf("status %q", status)
			}
			start := time.Now()
			if ending == "stop" {
				p.send(t, &relaywire.Stop{})
			}
			if err := p.parent.Close(); err != nil {
				t.Fatal(err)
			}
			refusal := false
			for {
				switch f := p.next(t).(type) {
				case *relaywire.Refusal:
					var r relay.Refusal
					if err := json.Unmarshal(f.Record, &r); err != nil {
						t.Fatal(err)
					}
					if r.Rule != "QL29" || !r.Truncated {
						t.Fatal(r)
					}
					refusal = true
				case *relaywire.Fault:
					t.Fatal(f)
				case *relaywire.Final:
					if time.Since(start) > 2*time.Second {
						t.Fatal("stop did not cancel grade promptly")
					}
					if !refusal {
						t.Fatal("missing straggler refusal")
					}
					if err := c.Close(); err != nil {
						t.Fatal(err)
					}
					return
				}
			}
		})
	}
}
func TestUnknownCloseAndFailedIdentity(t *testing.T) {
	p := startPipe(t, pipeConfig("http://127.0.0.1:1"))
	p.next(t)
	p.send(t, &relaywire.Close{Invocation: "missing", Segment: "0123456789abcdef"})
	f, ok := p.next(t).(*relaywire.Closed)
	if !ok || f.Invocation != "missing" || f.Error != "unknown relay invocation" {
		t.Fatalf("fault %#v", f)
	}
	p.send(t, &relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)})
	for {
		if f, ok := p.next(t).(*relaywire.EngineResult); ok {
			if f.Handled || f.Cause != "fake API identity request failed" {
				t.Fatal(f)
			}
			break
		}
	}
}

func TestConfigNonBasicParts(t *testing.T) {
	c := pipeConfig("https://upstream.invalid")
	c.Mode = "replay"
	c.Credentials = []relaywire.Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "X-User", Values: []string{"u"}}, {Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}}}
	p := startPipe(t, c)
	p.next(t)
	p.open(t, &relaywire.Open{Invocation: "enum", Segment: "0123456789abcdef", Engine: true})
	p.send(t, &relaywire.EngineRequest{ID: "request", Request: json.RawMessage(`{"segment":"0123456789abcdef","request":{"method":"GET","headers":{"X-User":["u"],"X-Key":["pql-synthetic-key"]}}}`)})
	for {
		if f, ok := p.next(t).(*relaywire.Match); ok {
			var match struct {
				Credentials []relay.State `json:"credentials"`
			}
			if err := json.Unmarshal(f.Request, &match); err != nil {
				t.Fatal(err)
			}
			if len(match.Credentials) != 2 || match.Credentials[0].State != "supplied" || match.Credentials[1].State != "supplied" {
				t.Fatal(match)
			}
			p.send(t, &relaywire.Playback{ID: f.ID, Unmatched: true})
			break
		}
	}
	for {
		if _, ok := p.next(t).(*relaywire.EngineResult); ok {
			return
		}
	}
}
