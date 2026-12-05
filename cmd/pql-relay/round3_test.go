package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/relay"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestRefusalFrameBoundDegrades(t *testing.T) {
	var b bytes.Buffer
	s := &session{writer: relaywire.NewWriter(&b, 1024)}
	large := strings.Repeat("<", 700000)
	if err := s.Refusal(relay.Refusal{Rule: "QL44", Status: 503, Invocation: "one", Request: relay.Request{Method: "GET", Headers: http.Header{"X-Large": {large}}, OriginalEncoding: []string{large}}, RawHeaders: []byte(large)}); err != nil {
		t.Fatal(err)
	}
	f, err := relaywire.NewReader(&b, 1024).Read()
	if err != nil {
		t.Fatal(err)
	}
	frame, ok := f.(*relaywire.Refusal)
	if !ok {
		t.Fatalf("frame %T", f)
	}
	var r relay.Refusal
	if err := json.Unmarshal(frame.Record, &r); err != nil {
		t.Fatal(err)
	}
	if r.Rule != "QL44" || r.Status != 503 || !r.RequestTruncated || !r.HeadersTruncated || !r.Truncated || r.Request.Method != "GET" || r.Request.Headers != nil || r.Request.OriginalEncoding != nil || r.RawHeaders != nil {
		t.Fatal("refusal degradation lost metadata or retained oversized fields")
	}
}
func TestNegativeConfigPacing(t *testing.T) {
	c := pipeConfig("https://upstream.invalid")
	c.PacingNanoseconds = -1
	var input, output bytes.Buffer
	if err := relaywire.NewWriter(&input, 0).Write(c); err != nil {
		t.Fatal(err)
	}
	if err := run(&input, &output); err == nil || err.Error() != "invalid pacing" {
		t.Fatal(err)
	}
	if output.Len() != 0 {
		t.Fatal("invalid config emitted frames")
	}
}

func TestLargeEncodingOnRefusalAndExchange(t *testing.T) {
	for _, discovery := range []bool{false, true} {
		t.Run(fmt.Sprint(discovery), func(t *testing.T) {
			c := pipeConfig("https://upstream.invalid")
			c.Bounds.ExchangeBytes = 1024
			p := startPipe(t, c)
			ready, ok := p.next(t).(*relaywire.Ready)
			if !ok {
				t.Fatal("ready")
			}
			p.send(t, &relaywire.Open{Invocation: "one", Segment: "0123456789abcdef", Discovery: discovery})
			response, err := http.Get("http://127.0.0.1:" + fmt.Sprint(ready.Port) + "/unknown")
			if err != nil {
				t.Fatal(err)
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if _, ok := p.next(t).(*relaywire.Refusal); !ok {
				t.Fatal("control refusal")
			}
			req, err := http.NewRequest("GET", fmt.Sprintf("http://127.0.0.1:%d/0123456789abcdef0123456789abcdef/0123456789abcdef", ready.Port), nil)
			if err != nil {
				t.Fatal(err)
			}
			req.Header.Set("Accept-Encoding", strings.Repeat("<", 70000))
			response, err = (&http.Client{Timeout: 3 * time.Second}).Do(req)
			if err != nil {
				t.Fatal(err)
			}
			body, err := io.ReadAll(response.Body)
			if err != nil {
				t.Fatal(err)
			}
			if discovery && string(body) != "pql: discovery makes no API call" {
				t.Fatal(string(body))
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
			want := 431
			if discovery {
				want = 503
			}
			if response.StatusCode != want {
				t.Fatal(response.StatusCode, want)
			}
			observed := false
			for !observed {
				switch f := p.next(t).(type) {
				case *relaywire.Exchange:
					if discovery || f.Class != "injected" {
						t.Fatal("wrong exchange")
					}
					observed = true
					var req relay.Request
					if err := json.Unmarshal(f.Request, &req); err != nil {
						t.Fatal(err)
					}
					var attr struct {
						RawHeaders []byte `json:"raw_headers"`
						Cause      string `json:"cause"`
					}
					if err := json.Unmarshal(f.Attribution, &attr); err != nil {
						t.Fatal(err)
					}
					if len(attr.RawHeaders) != 65536 || req.Target != "" || req.Headers == nil {
						t.Fatal("exchange degraded", attr.Cause)
					}
					if len(strings.Join(req.OriginalEncoding, "")) > 65536 {
						t.Fatal("encoding unbounded")
					}
				case *relaywire.Refusal:
					if !discovery {
						t.Fatal("431 emitted refusal")
					}
					observed = true
					var r relay.Refusal
					if err := json.Unmarshal(f.Record, &r); err != nil {
						t.Fatal(err)
					}
					if r.Rule != "QL44" || len(r.RawHeaders) != 65536 || !r.HeadersTruncated || r.Request.Headers == nil || len(strings.Join(r.Request.OriginalEncoding, "")) > 65536 {
						t.Fatal("refusal encoding unbounded")
					}
				case *relaywire.Fault:
					t.Fatal(f)
				}
			}
		})
	}
}
