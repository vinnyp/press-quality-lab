package relay

import (
	"bufio"
	"context"
	"crypto/x509"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func TestHeaderCapturePipelines(t *testing.T) {
	for _, mode := range []string{"none", "length", "chunked", "lf", "blank", "431body"} {
		t.Run(mode, func(t *testing.T) {
			var calls atomic.Int32
			h, s := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) {
				calls.Add(1)
				capture, ok := r.Context().Value(headerKey{}).(*headerConn)
				if !ok {
					return nil, errors.New("missing raw header connection")
				}
				until := time.Now().Add(time.Second)
				captured := false
				for time.Now().Before(until) {
					capture.mu.Lock()
					captured = len(capture.nextHeader) > 0
					capture.mu.Unlock()
					if captured {
						break
					}
					time.Sleep(time.Millisecond)
				}
				if !captured {
					t.Error("pipelined prefix never reached background read")
				}
				return answer(r)
			})
			address := listenRelay(t, h)
			c, err := net.DialTimeout("tcp", strings.TrimPrefix(address, "http://"), time.Second)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := c.Close(); err != nil {
					t.Error(err)
				}
			}()
			if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
				t.Fatal(err)
			}
			first := "GET " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\n\r\n"
			body := ""
			if mode == "length" || mode == "lf" || mode == "blank" {
				body = strings.Repeat("b", 1100000)
				first = fmt.Sprintf("POST %s HTTP/1.1\r\nHost: %s\r\nContent-Length: %d\r\n\r\n", targetPath(), h.cfg.Address, len(body))
			}
			if mode == "chunked" {
				first = "POST " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nTransfer-Encoding: chunked\r\n\r\n"
				body = "4\r\nbody\r\n0\r\nX-Trailer: value\r\n\r\n"
			}
			if mode == "lf" {
				first = strings.ReplaceAll(first, "\r\n", "\n")
			}
			second := "GET " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nX-Large: " + strings.Repeat("x", 70000) + "\r\n\r\n"
			if mode == "blank" {
				body += "\r\n\r\n"
			}
			secondBody := ""
			if mode == "431body" {
				second = strings.Replace(second, "X-Large:", "Content-Length: 4\r\nX-Large:", 1)
				secondBody = "body"
			}
			third := "GET /missing HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nX-Third: distinct\r\nConnection: close\r\n\r\n"
			wrote := make(chan error, 1)
			go func() { _, err := io.WriteString(c, first+body+second+secondBody+third); wrote <- err }()
			reader := bufio.NewReader(c)
			for _, want := range []int{200, 431, 400} {
				response, err := http.ReadResponse(reader, nil)
				if err != nil {
					t.Fatal(err)
				}
				if response.StatusCode != want {
					t.Fatalf("status %d want %d", response.StatusCode, want)
				}
				if _, err := io.Copy(io.Discard, response.Body); err != nil {
					t.Fatal(err)
				}
				if err := response.Body.Close(); err != nil {
					t.Fatal(err)
				}
			}
			if err := awaitValue(t, wrote); err != nil {
				t.Fatal(err)
			}
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			if calls.Load() != 1 || len(s.ex) != 2 || len(s.ref) != 1 || h.UnreadableHeaders() != 0 {
				t.Fatalf("calls=%d ex=%d ref=%d unreadable=%d", calls.Load(), len(s.ex), len(s.ref), h.UnreadableHeaders())
			}
			if string(s.ref[0].RawHeaders) != third || s.ref[0].Rule != "QL29" || s.ref[0].Request.Headers.Get("X-Third") != "distinct" {
				t.Fatal("third capture drifted")
			}
			if len(s.ex[0].RawHeaders) != len(first) || string(s.ex[0].RawHeaders) != first || string(s.ex[1].RawHeaders) != second[:65536] {
				t.Fatal("exchange raw header capture drifted")
			}
			if mode == "length" || mode == "lf" || mode == "blank" {
				if string(s.ex[0].Request.Body) != strings.TrimSuffix(body, "\r\n\r\n") {
					t.Fatal("body corrupted")
				}
			}
		})
	}
}

func TestOversizedRefusalPrecedence(t *testing.T) {
	for _, mode := range []string{"discovery", "late", "unknown", "target"} {
		t.Run(mode, func(t *testing.T) {
			var calls int
			h, s := roundFixture(t, Config{}, Invocation{Discovery: mode == "discovery"}, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
			if mode == "late" {
				if err := h.Close("one", testSegment); err != nil {
					t.Fatal(err)
				}
			}
			target := targetPath()
			want, rule := 503, "QL44"
			if mode == "late" {
				want, rule = 409, "QL34"
			}
			if mode == "unknown" {
				target = "/unknown"
				want, rule = 400, "QL29"
			}
			if mode == "target" {
				target += "/" + strings.Repeat("x", 70000)
				want, rule = 431, ""
			}
			r := httptest.NewRequest("GET", target, nil)
			r.Header.Set("Accept-Encoding", strings.Repeat("<", 70000))
			w, _ := serve(t, h, r)
			if w.Code != want || calls != 0 {
				t.Fatal(w.Code, calls)
			}
			if rule == "" {
				if len(s.ex) != 1 || s.ex[0].Request.Target != strings.Repeat("x", 70000)[:65536] || !s.ex[0].RequestTruncated || headerSize(s.ex[0].Request.Headers) > 65536 || len(strings.Join(s.ex[0].Request.OriginalEncoding, "")) > 65536 {
					t.Fatal("target not bounded")
				}
				return
			}
			if len(s.ref) != 1 || s.ref[0].Rule != rule || !s.ref[0].HeadersTruncated || headerSize(s.ref[0].Request.Headers) > 65536 || len(strings.Join(s.ref[0].Request.OriginalEncoding, "")) > 65536 {
				t.Fatal("refusal not bounded or wrong rule")
			}
		})
	}
}

func TestNegativePacing(t *testing.T) {
	c := Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}
	h, err := NewHandler(c, roundTrip(answer), &observations{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	c.Pacing = -time.Nanosecond
	if _, err := NewHandler(c, roundTrip(answer), &observations{}, nil); err == nil || err.Error() != "invalid relay bounds or dependencies" {
		t.Fatal(err)
	}
	// Defensive release uses the same <=0 condition as acquisition.
	h.cfg.Pacing = -time.Nanosecond
	done := make(chan struct{})
	go func() { h.finishUpstream(); close(done) }()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("negative pacing release blocked")
	}
}

func TestPacingSlotReleasedOnFailure(t *testing.T) {
	for _, kind := range []string{"transport", "headers"} {
		t.Run(kind, func(t *testing.T) {
			var calls atomic.Int32
			h, s := roundFixture(t, Config{Pacing: 20 * time.Millisecond}, Invocation{}, func(r *http.Request) (*http.Response, error) {
				if calls.Add(1) == 1 {
					if kind == "transport" {
						return nil, errors.New("dial refused")
					}
					a := okResponse(r)
					a.Header.Set("X-Large", strings.Repeat("x", 70000))
					return a, nil
				}
				return answer(r)
			})
			_, aborted := serve(t, h, httptest.NewRequest("GET", targetPath(), nil))
			if !aborted {
				t.Fatal("control failure missing")
			}
			done := make(chan int, 1)
			go func() { w, _ := serve(t, h, httptest.NewRequest("GET", targetPath(), nil)); done <- w.Code }()
			select {
			case code := <-done:
				if code != 200 || calls.Load() != 2 || len(s.ex) != 2 {
					t.Fatal(code, calls.Load(), len(s.ex))
				}
			case <-time.After(time.Second):
				t.Fatal("pacing slot leaked")
			}
		})
	}
}

func TestRealTransportResponseHeaderBound(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("X-Large", strings.Repeat("x", 70000))
		w.WriteHeader(403)
	}))
	defer upstream.Close()
	pool := x509.NewCertPool()
	pool.AddCert(upstream.Certificate())
	tr, err := NewTransport(Bounds{Dial: time.Second, TLSHandshake: time.Second, ResponseHeader: time.Second}, pool)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	h, s := roundFixture(t, Config{Origin: upstream.URL}, Invocation{}, answer)
	h.transport = tr
	_, aborted := serve(t, h, httptest.NewRequest("GET", targetPath(), nil))
	if !aborted || len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.ex[0].Closed != "bound" || s.ex[0].Cause != "exchange_bound" || s.ex[0].Response != nil {
		t.Fatal("real transport failed to bound headers", s.ex)
	}
}

func TestCanaryHeaderCutKeepsStatus(t *testing.T) {
	calls := 0
	h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Stimulus: "canary_bad_key"}, func(r *http.Request) (*http.Response, error) {
		calls++
		a := okResponse(r)
		a.StatusCode = 403
		a.Header.Set("X-Large", strings.Repeat("x", 70000))
		return a, nil
	})
	for range 2 {
		r := httptest.NewRequest("GET", targetPath(), nil)
		r.Header.Set("X-Key", "pql-synthetic-bad")
		serve(t, h, r)
	}
	if calls != 1 || len(s.ex) != 2 || s.ex[0].Response != nil || s.ex[0].Closed != "bound" || s.ex[1].Response.Status != 403 || s.ex[1].Class != "injected" {
		t.Fatal("canary lost received status")
	}
}

func TestCanaryClaimReleasedBeforeRoundTrip(t *testing.T) {
	for _, kind := range []string{"identity", "pacing", "count"} {
		t.Run(kind, func(t *testing.T) {
			c := Config{Credentials: []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}
			if kind == "identity" {
				c.Origin = "http://127.0.0.1:1"
			}
			if kind == "pacing" {
				c.Pacing = time.Second
				c.Whole = 20 * time.Millisecond
			}
			if kind == "count" {
				c.RequestLimit = 1
			}
			calls := 0
			h, s := roundFixture(t, c, Invocation{Stimulus: "canary_bad_key"}, func(r *http.Request) (*http.Response, error) {
				calls++
				a := okResponse(r)
				a.StatusCode = 403
				return a, nil
			})
			if kind == "pacing" {
				h.next = time.Now().Add(time.Second)
			}
			if kind == "count" {
				h.calls = 1
			}
			send := func() {
				r := httptest.NewRequest("GET", targetPath(), nil)
				r.Header.Set("X-Key", "pql-synthetic-bad")
				serve(t, h, r)
			}
			send()
			if calls != 0 {
				t.Fatal("unexpected forwarding")
			}
			h.mu.Lock()
			h.fault = nil
			h.identified = true
			h.calls = 0
			h.mu.Unlock()
			h.next = time.Time{}
			send()
			if calls != 1 || s.ex[len(s.ex)-1].Response.Status != 403 {
				t.Fatal("claim consumed before RoundTrip", calls)
			}
		})
	}
}

func TestOutstandingIncludesRequestBody(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", targetPath(), nil)
	r.Body = io.NopCloser(&delayedBody{at: time.Now().Add(40 * time.Millisecond)})
	serve(t, h, r)
	if s.upOpen != s.ex[0].Start || s.upClose-s.upOpen < 30*time.Millisecond {
		t.Fatal("body outside outstanding interval")
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
}

type delayedBody struct{ at time.Time }

func (r *delayedBody) Read([]byte) (int, error) { time.Sleep(time.Until(r.at)); return 0, io.EOF }

func TestOutstandingReplayEndsAtPlayback(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Mode: "replay"}, roundTrip(answer), s, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) {
		time.Sleep(40 * time.Millisecond)
		return &Response{Status: 200, Class: "answered"}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	if s.upOpen != s.ex[0].Start || s.upClose-s.upOpen < 30*time.Millisecond {
		t.Fatal("playback outside outstanding interval")
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
}

func TestAuthorizationLocationAndWhitespace(t *testing.T) {
	for _, mode := range []string{"query", "undeclared", "basic"} {
		t.Run(mode, func(t *testing.T) {
			c := Config{Credentials: []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}}}}
			target := targetPath()
			if mode == "query" {
				c.Credentials = []Credential{{Env: "KEY", Location: "query", Name: "Authorization", Secret: true, Values: []string{"pql-synthetic-key"}}}
				target += "?Authorization="
			}
			if mode == "basic" {
				c.Credentials = []Credential{{Env: "USER", Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"u"}, PartOf: "KEY"}, {Env: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true, Values: []string{"pql-synthetic-key"}}}
			}
			h, s := roundFixture(t, c, Invocation{Given: true}, answer)
			r := httptest.NewRequest("GET", target, nil)
			if mode == "undeclared" {
				r.Header.Set("Authorization", "  Bearer pql-synthetic-key  ")
			}
			if mode == "basic" {
				r.Header.Set("Authorization", "bAsIc   dTpwcWwtc3ludGhldGljLWtleQ==")
			}
			serve(t, h, r)
			want := "answered"
			if mode == "query" {
				want = "foreign"
			}
			if s.ex[0].Class != want {
				t.Fatal(s.ex[0].Class, want)
			}
		})
	}
}

type heldResponseWriter struct {
	*httptest.ResponseRecorder
	entered, release chan struct{}
}

func (w heldResponseWriter) Write(b []byte) (int, error) {
	close(w.entered)
	select {
	case <-w.release:
	case <-time.After(10 * time.Second):
		return 0, errors.New("writer release timed out")
	}
	return w.ResponseRecorder.Write(b)
}
func TestOutstandingEndsBeforeSubjectWrite(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			s := &timingSink{}
			h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Mode: mode}, roundTrip(answer), s, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) {
				return &Response{Status: 200, Class: "answered"}, nil
			}))
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
				t.Fatal(err)
			}
			w := heldResponseWriter{ResponseRecorder: httptest.NewRecorder(), entered: make(chan struct{}), release: make(chan struct{})}
			done := make(chan struct{})
			go func() { serve(t, h, httptest.NewRequest("GET", targetPath(), nil), w); close(done) }()
			awaitValue(t, w.entered)
			closed := s.upClose > s.upOpen
			close(w.release)
			awaitValue(t, done)
			if !closed {
				t.Fatal("subject writing prolonged outstanding time")
			}
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
		})
	}
}

func TestIdentityOutstandingIncludesPacing(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Origin: "http://127.0.0.1:1", Prefix: testPrefix, Address: "127.0.0.1:1234", Pacing: time.Second}, roundTrip(func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.Body = io.NopCloser(strings.NewReader("pql-fake-api-identity-1"))
		return a, nil
	}), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	h.next = time.Now().Add(40 * time.Millisecond)
	if err := h.Identity(context.Background(), "identity"); err != nil {
		t.Fatal(err)
	}
	if len(s.ex) != 1 || s.upOpen != s.ex[0].Start || s.upOpen > s.ownOpen || s.ownClose-s.ownOpen < 30*time.Millisecond {
		t.Fatal("identity pacing outside outstanding interval")
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
}
