package relay

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func serve(t *testing.T, h *Handler, r *http.Request, writers ...http.ResponseWriter) (w *httptest.ResponseRecorder, aborted bool) {
	t.Helper()
	w = httptest.NewRecorder()
	defer func() {
		if p := recover(); p != nil {
			if p != http.ErrAbortHandler {
				t.Errorf("unexpected handler panic: %v", p)
			}
			aborted = true
		}
	}()
	r.Host = h.cfg.Address
	writer := http.ResponseWriter(w)
	if len(writers) != 0 {
		writer = writers[0]
	}
	h.ServeHTTP(writer, r)
	return
}
func targetPath() string { return "/" + testPrefix + "/" + testSegment }
func TestDiscoveryContract(t *testing.T) {
	calls := 0
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
	if request(h, targetPath()).Code != 200 {
		t.Fatal("control")
	}
	h.segments[testSegment].inv.Discovery = true
	w := request(h, targetPath())
	if w.Code != 503 || w.Body.String() != "pql: discovery makes no API call" || calls != 1 || len(s.ref) != 1 || s.ref[0].Status != 503 || s.ref[0].Rule != "QL44" {
		t.Fatalf("discovery %d %q %#v calls=%d", w.Code, w.Body, s.ref, calls)
	}
}
func TestForwardedFields(t *testing.T) {
	for _, base := range []string{"/", "/v1"} {
		t.Run(strings.ReplaceAll(base, "/", "root"), func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				want := strings.TrimSuffix(base, "/") + "/a%2fb"
				if r.URL.EscapedPath() != want || r.URL.RawQuery != "q=x%2Fy" || r.URL.Host != "upstream.invalid" || r.Host != "upstream.invalid" {
					t.Errorf("URL %#v", r.URL)
				}
				b, err := io.ReadAll(r.Body)
				if err != nil || string(b) != "body" {
					t.Errorf("body %q %v", b, err)
				}
				return answer(r)
			})
			h.cfg.BasePath = base
			serve(t, h, httptest.NewRequest("POST", targetPath()+"/a%2fb?q=x%2Fy", strings.NewReader("body")))
			if s.ex[0].Closed != "completed" {
				t.Fatal(s.ex)
			}
		})
	}
	h, _ := fixture(t, func(r *http.Request) (*http.Response, error) {
		if r.URL.Path != "/v1" {
			t.Error(r.URL)
		}
		return answer(r)
	})
	request(h, targetPath())
}
func TestExactRedirectAndFollowAttribution(t *testing.T) {
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.StatusCode = 302
		a.Header.Set("Location", "https://upstream.invalid:443/v1/a%2fb?q=x")
		return a, nil
	})
	w := request(h, targetPath()+"/old")
	want := "http://127.0.0.1:1234" + targetPath() + "/a%2fb?q=x"
	if w.Header().Get("Location") != want || s.ex[0].RewrittenLocation != want {
		t.Fatalf("Location %q", w.Header().Get("Location"))
	}
	u, err := url.Parse(want)
	if err != nil {
		t.Fatal(err)
	}
	request(h, u.RequestURI())
	if len(s.ex) != 2 || s.ex[1].Invocation != "one" || s.ex[1].Request.Target != "a%2fb?q=x" {
		t.Fatal(s.ex)
	}
	h.transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.StatusCode = 201
		a.Header.Set("Location", "/v1/items")
		return a, nil
	})
	if request(h, targetPath()).Header().Get("Location") != "/v1/items" || s.ex[2].RewrittenLocation != "" {
		t.Fatal("non-redirect rewrite")
	}
}
func TestForeignRawHeadersAndStrictQuery(t *testing.T) {
	for index, row := range []struct {
		name, value string
		foreign     bool
	}{
		{"Authorization", "Bearer pql-synthetic-key", false}, {"Authorization", "Bearer pql-synthetic-bad", false},
		{"Authorization", "Bearer pql-synthetic-key extra", true}, {"Authorization", "Bearer", false}, {"Authorization", "", false},
		{"Cookie", "pql-synthetic-key", false}, {"Cookie", "bare-foreign-token", true}, {"Cookie", "x=pql-synthetic-key", false},
		{"Proxy-Authorization", "Basic foreign", true},
	} {
		t.Run(fmt.Sprintf("header%d", index), func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				calls++
				a := okResponse(r)
				a.StatusCode = 401
				return a, nil
			})
			h.cfg.Credentials = []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}, BadValues: []string{"pql-synthetic-bad"}}, {Env: "USER", Values: []string{"u"}}}
			h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
			r := httptest.NewRequest("GET", targetPath(), nil)
			r.Header.Set(row.name, row.value)
			serve(t, h, r)
			want := "answered"
			if row.foreign {
				want = "foreign"
			}
			if s.ex[0].Class != want || (calls == 0) != row.foreign {
				t.Fatalf("class %s calls %d", s.ex[0].Class, calls)
			}
		})
	}
	for index, query := range []string{"key=pql-synthetic-key", "key=pql-synthetic-key;key=other", "key=%zz"} {
		t.Run(fmt.Sprintf("query%d", index), func(t *testing.T) {
			h, s := fixture(t, answer)
			h.cfg.Credentials = []Credential{{Env: "KEY", Location: "query", Name: "key", Secret: true, Values: []string{"pql-synthetic-key"}}}
			h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
			request(h, targetPath()+"?"+query)
			want := "foreign"
			if query == "key=pql-synthetic-key" {
				want = "answered"
			}
			if s.ex[0].Class != want {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestDeclaredCookieHeaderAndDerivedCookie(t *testing.T) {
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.Header.Set("Set-Cookie", "session=pql-synthetic-session; Path=/")
		return a, nil
	})
	h.cfg.Credentials = []Credential{{Env: "KEY", Location: "cookie", Name: "session", Secret: true, Values: []string{"pql-synthetic-key"}}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	h.cfg.ResponseHeaders = []string{"Set-Cookie"}
	request(h, targetPath())
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("Cookie", "session=pql-synthetic-session; other=ordinary")
	serve(t, h, r)
	if s.ex[1].Class != "answered" || s.ex[1].Credentials[0].State != "derived" {
		t.Fatal(s.ex)
	}
}
func TestBasicPairAndCanaryGradeScope(t *testing.T) {
	var calls atomic.Int32
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		calls.Add(1)
		a := okResponse(r)
		a.StatusCode = 403
		return a, nil
	})
	h.cfg.Credentials = []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"pql-synthetic-user"}}, {Env: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true, Values: []string{"pql-synthetic-key"}, BadValues: []string{"pql-synthetic-bad"}}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	h.badForms = credentialForms(h.cfg.Credentials, true)
	h.segments[testSegment].inv.Stimulus = "canary_bad_key"
	h.segments[testSegment].inv.Command = "first"
	send := func(user, key string) {
		r := httptest.NewRequest("GET", targetPath(), nil)
		r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+key)))
		serve(t, h, r)
	}
	send("pql-synthetic-user", "pql-synthetic-key")
	if calls.Load() != 0 || s.ex[0].Class != "injected" || s.ex[0].Response.Status != 401 {
		t.Fatal("missing canary forwarded")
	}
	send("alternate-user", "pql-synthetic-bad")
	h.segments[testSegment].inv.Command = "second"
	send("alternate-user", "pql-synthetic-bad")
	if calls.Load() != 1 || s.ex[1].Class != "answered" || s.ex[2].Class != "injected" || s.ex[2].Response.Status != 403 {
		t.Fatalf("canary %#v calls %d", s.ex, calls.Load())
	}
}
func TestCanaryCommandScopeAndRetryAfterRecord(t *testing.T) {
	calls := 0
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		a := okResponse(r)
		a.StatusCode = 403
		return a, nil
	})
	h.cfg.Credentials = []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	h.badForms = credentialForms(h.cfg.Credentials, true)
	h.segments[testSegment].inv.Stimulus = "canary_bad_key"
	for _, command := range []string{"a", "a", "b"} {
		h.segments[testSegment].inv.Command = command
		r := httptest.NewRequest("GET", targetPath(), nil)
		r.Header.Set("X-Key", "pql-synthetic-bad")
		serve(t, h, r)
	}
	if calls != 2 || s.ex[1].Response.Status != 403 || s.ex[1].Class != "injected" {
		t.Fatal(s.ex, calls)
	}
	for _, stimulus := range []string{"injected_429", "injected_5xx"} {
		t.Run(stimulus, func(t *testing.T) {
			h, s := fixture(t, answer)
			h.segments[testSegment].inv.Stimulus = stimulus
			request(h, targetPath())
			if s.ex[0].Response.Headers.Get("Retry-After") != "1" {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestToolBarrierWhileOutstanding(t *testing.T) {
	entered, release := make(chan struct{}), make(chan struct{})
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		close(entered)
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-release:
			return answer(r)
		}
	})
	h.segments[testSegment].inv.Tool = true
	done := make(chan struct{})
	go func() { request(h, targetPath()); close(done) }()
	awaitValue(t, entered)
	closed := make(chan error, 1)
	go func() { closed <- h.Close("one", testSegment) }()
	select {
	case err := <-closed:
		t.Fatalf("early barrier %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	s.mu.Lock()
	n := len(s.ex)
	s.mu.Unlock()
	if n != 0 {
		t.Fatal("exchange before upstream release")
	}
	close(release)
	select {
	case err := <-closed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("barrier hung")
	}
	awaitValue(t, done)
	if len(s.ex) != 1 || s.ex[0].Class != "answered" {
		t.Fatal(s.ex)
	}
}
func TestSubjectAbandonment(t *testing.T) {
	entered := make(chan struct{})
	exited := make(chan struct{})
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		close(entered)
		awaitValue(t, r.Context().Done())
		close(exited)
		return nil, r.Context().Err()
	})
	ctx, cancel := context.WithCancel(context.Background())
	r := httptest.NewRequest("GET", targetPath(), nil).WithContext(ctx)
	done := make(chan bool, 1)
	go func() { _, aborted := serve(t, h, r); done <- aborted }()
	awaitValue(t, entered)
	cancel()
	select {
	case <-exited:
	case <-time.After(time.Second):
		t.Fatal("upstream not canceled")
	}
	if !awaitValue(t, done) || len(s.ex) != 1 || s.ex[0].Closed != "abandoned" || s.ex[0].Class != "remote-failed" || s.ex[0].Response != nil {
		t.Fatal(s.ex)
	}
}
func TestMidBodyFailureAndSanitizedCause(t *testing.T) {
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.Body = io.NopCloser(io.MultiReader(strings.NewReader("partial"), errorReader{io.ErrUnexpectedEOF}))
		return a, nil
	})
	r := httptest.NewRequest("GET", targetPath(), nil)
	_, aborted := serve(t, h, r)
	if !aborted || s.ex[0].Closed != "failed" || s.ex[0].Class != "remote-failed" || s.ex[0].Response != nil {
		t.Fatal(s.ex)
	}
	h.transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		return nil, &url.Error{Op: "Get", URL: r.URL.String(), Err: errors.New("dial refused")}
	})
	serve(t, h, httptest.NewRequest("GET", targetPath()+"?key=pql-synthetic-secret", nil))
	if s.ex[1].TransportCause != "dial refused" || strings.Contains(s.ex[1].TransportCause, "pql-synthetic-secret") {
		t.Fatal(s.ex)
	}
}

type errorReader struct{ err error }

func (r errorReader) Read([]byte) (int, error) { return 0, r.err }
func TestReplayContracts(t *testing.T) {
	h, s := fixture(t, answer)
	h.cfg.Mode = "replay"
	h.cfg.ResponseHeaders = []string{"Session"}
	h.cfg.Credentials = []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	n := 0
	h.playback = playbackFunc(func(_ context.Context, _ string, _ Request, states []State) (*Response, error) {
		n++
		switch n {
		case 1:
			return nil, nil
		case 2:
			return &Response{Status: 302, Class: "answered", Headers: http.Header{"Location": {"/v1/items"}, "Session": {"pql-mask-session"}, "Content-Encoding": {"gzip"}, "Content-Length": {"99"}}, Body: []byte("decoded")}, nil
		case 3:
			if states[0].State != "derived" {
				t.Error(states)
			}
			return &Response{Class: "remote-failed"}, nil
		}
		return nil, nil
	})
	w := request(h, targetPath())
	if w.Code != 503 || w.Body.String() != "pql: not recorded" || s.ex[0].Class != "unmatched" {
		t.Fatal(w, s.ex)
	}
	w = request(h, targetPath())
	if w.Code != 302 || w.Header().Get("Location") != "http://127.0.0.1:1234"+targetPath()+"/items" || w.Header().Get("Content-Encoding") != "" || w.Header().Get("Content-Length") != "7" || w.Body.String() != "decoded" {
		t.Fatal(w)
	}
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-Key", "pql-mask-session")
	_, aborted := serve(t, h, r)
	if !aborted || s.ex[2].Response != nil || s.ex[2].Class != "remote-failed" {
		t.Fatal(s.ex)
	}
}
func TestEngineOriginFormNilHeaders(t *testing.T) {
	calls := 0
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
	if err := h.EngineRequest(context.Background(), testSegment, Request{Method: "GET", Target: "items"}); err != nil {
		t.Fatal(err)
	}
	if calls != 1 || len(s.ex) != 1 || s.ex[0].Class != "answered" || len(s.ref) != 0 {
		t.Fatal(calls, s.ex, s.ref)
	}
}
func TestPacingOwnTimeAndNoSerialization(t *testing.T) {
	h, s := fixture(t, answer)
	h.cfg.Pacing = 25 * time.Millisecond
	request(h, targetPath())
	deadline := h.next
	request(h, targetPath())
	// Pacing ends at the previous response's deadline, not one full pacing
	// interval after the next request starts.
	if h.epoch.Add(s.ex[1].End).Before(deadline) || s.ex[1].Own <= 0 || s.ex[1].End-s.ex[1].Start < s.ex[1].Own {
		t.Fatal(s.ex)
	}
	entered := make(chan struct{}, 2)
	release := make(chan struct{})
	h.transport = roundTrip(func(r *http.Request) (*http.Response, error) {
		entered <- struct{}{}
		awaitValue(t, release)
		return answer(r)
	})
	h.cfg.Pacing = 0
	done := make(chan struct{}, 2)
	for range 2 {
		go func() { request(h, targetPath()); done <- struct{}{} }()
	}
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	for range 2 {
		select {
		case <-entered:
		case <-time.After(time.Second):
			t.Fatal("zero pacing serialized")
		}
	}
	// Release before fixture cleanup waits for the in-flight requests.
	releaseOnce.Do(func() { close(release) })
	for range 2 {
		awaitValue(t, done)
	}
}
func TestValidationAndCredentialForms(t *testing.T) {
	for index, origin := range []string{"http://127.0.0.1:1", "http://[::1]:1", "http://127.0.0.2:1", "http://127.0.0.1", "http://localhost:1", "http://example.invalid:1"} {
		t.Run(fmt.Sprintf("origin%d", index), func(t *testing.T) {
			_, err := NewHandler(Config{Origin: origin, Prefix: testPrefix}, roundTrip(answer), &observations{}, nil)
			valid := origin == "http://127.0.0.1:1" || origin == "http://[::1]:1"
			if (err == nil) != valid {
				t.Fatal(err)
			}
		})
	}
	h, _ := fixture(t, answer)
	if err := h.Open(Invocation{ID: "bad", Segment: "1123456789abcdef", Stimulus: "unknown"}); err == nil {
		t.Fatal("unknown stimulus forwarded")
	}
	if !contains(valueForms("a b+"), "a%20b%2B") || len(partialValues("x", "long-prefix", "printable")) != 0 {
		t.Fatal("credential forms")
	}
}
func TestPlainRequestAndWireGzipBounds(t *testing.T) {
	for _, coding := range []string{"identity", "gzip", "br"} {
		t.Run(coding, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
			h.cfg.BodyLimit = 4
			r := httptest.NewRequest("POST", targetPath(), bytes.NewReader([]byte("123456789")))
			r.Header.Set("Content-Encoding", coding)
			w, _ := serve(t, h, r)
			if w.Code != 413 || calls != 0 || s.ex[0].Cause != "exchange_bound" || s.ex[0].MaskingUnconfirmed {
				t.Fatal(w, s.ex, calls)
			}
		})
	}
	h, s := fixture(t, answer)
	r := httptest.NewRequest("POST", targetPath(), strings.NewReader("br-data"))
	r.Header.Set("Content-Encoding", "br")
	serve(t, h, r)
	if !s.ex[0].MaskingUnconfirmed {
		t.Fatal(s.ex)
	}
}

func TestIncompleteRefusalKeepsRawTarget(t *testing.T) {
	entered := make(chan struct{})
	h, s := fixture(t, answer)
	r := httptest.NewRequest("POST", targetPath()+"/items?q=x", nil)
	r.Header.Set("Accept", "application/json")
	r = r.WithContext(context.WithValue(r.Context(), headerKey{}, &headerConn{header: []byte("POST " + targetPath() + "/items?q=x HTTP/1.1\r\nAccept: application/json\r\n\r\n")}))
	r.Body = &incompleteBody{entered: entered, done: h.segments[testSegment].ctx.Done()}
	finished := make(chan bool, 1)
	go func() { _, aborted := serve(t, h, r); finished <- aborted }()
	awaitValue(t, entered)
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	if !awaitValue(t, finished) || len(s.ex) != 0 || len(s.ref) != 1 || !s.ref[0].Incomplete || s.ref[0].Status != 0 || s.ref[0].Rule != "QL34" || s.ref[0].Request.Target != targetPath()+"/items?q=x" || !strings.Contains(string(s.ref[0].RawHeaders), "Accept: application/json") {
		t.Fatal(s.ex, s.ref)
	}
}

type incompleteBody struct {
	entered chan struct{}
	done    <-chan struct{}
}

func (b *incompleteBody) Read([]byte) (int, error) {
	close(b.entered)
	select {
	case <-b.done:
	case <-time.After(10 * time.Second):
		return 0, errors.New("body cancellation timed out")
	}
	return 0, io.ErrUnexpectedEOF
}
func (*incompleteBody) Close() error { return nil }
func TestTimeBoundsAndUpstreamExit(t *testing.T) {
	for _, phase := range []string{"headers", "body"} {
		t.Run(phase, func(t *testing.T) {
			entered, ended := make(chan struct{}), make(chan struct{})
			upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				close(entered)
				defer close(ended)
				if phase == "body" {
					w.WriteHeader(200)
					if _, err := io.WriteString(w, "partial"); err != nil {
						return
					}
					if err := http.NewResponseController(w).Flush(); err != nil {
						return
					}
				}
				awaitValue(t, r.Context().Done())
			}))
			defer upstream.Close()
			// The headers phase needs the response-header bound to fire. The body
			// phase needs the whole-exchange bound to be the one that cuts the
			// body, after the handler has run and flushed, so only that bound
			// stays short there; the others are far above any scheduling delay.
			bounds, whole := Bounds{Dial: time.Second, Idle: 20 * time.Millisecond, ResponseHeader: 20 * time.Millisecond}, 80*time.Millisecond
			if phase == "body" {
				bounds.Idle, bounds.ResponseHeader, whole = 5*time.Second, 5*time.Second, 300*time.Millisecond
			}
			tr, err := NewTransport(bounds, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer tr.CloseIdleConnections()
			tr.TLSClientConfig.RootCAs = x509.NewCertPool()
			tr.TLSClientConfig.RootCAs.AddCert(upstream.Certificate())
			s := &observations{}
			h, err := NewHandler(Config{Origin: upstream.URL, Prefix: testPrefix, Address: "127.0.0.1:1234", Whole: whole}, tr, s, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			request(h, targetPath())
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			if phase == "body" && time.Since(start) > 3*time.Second {
				t.Fatal("the whole-exchange bound did not end the exchange; a longer bound did")
			}
			// httptest's Close returns only when every handler has returned, and
			// a handler returns only when the relay has ended its upstream
			// request. A bounded wait on Close therefore detects a leaked upstream
			// goroutine without assuming the handler ran: on a loaded runner the
			// bounds can expire before the request reaches it.
			closed := make(chan struct{})
			go func() { upstream.Close(); close(closed) }()
			select {
			case <-closed:
			case <-time.After(10 * time.Second):
				t.Fatal("upstream goroutine leaked")
			}
			select {
			case <-entered:
				<-ended
			default:
				// The request never reached the handler. That is a legitimate
				// ending for the headers phase, where nothing was answered, but
				// the body phase needs its partial response.
				if phase == "body" {
					t.Fatal("upstream handler never ran")
				}
			}
			if len(s.ex) != 1 || s.ex[0].Closed != "bound" || s.ex[0].Cause != "exchange_bound" {
				t.Fatal(s.ex)
			}
			if phase == "headers" {
				if s.ex[0].Class != "remote-failed" || s.ex[0].Response != nil {
					t.Fatal(s.ex)
				}
			} else if s.ex[0].Class != "answered" || s.ex[0].Response.Status != 200 || s.ex[0].Response.BodyBytes != 7 || s.ex[0].Response.Body != nil || s.ex[0].Response.WireBody != nil {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestResponseSizeBoundMetadata(t *testing.T) {
	for _, coding := range []string{"identity", "gzip"} {
		t.Run(coding, func(t *testing.T) {
			data := []byte(strings.Repeat("x", 5000))
			if coding == "gzip" {
				var b bytes.Buffer
				z := gzip.NewWriter(&b)
				if _, err := z.Write(data); err != nil {
					t.Fatal(err)
				}
				if err := z.Close(); err != nil {
					t.Fatal(err)
				}
				data = b.Bytes()
			}
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.Header.Set("Content-Encoding", coding)
				a.Body = io.NopCloser(bytes.NewReader(data))
				return a, nil
			})
			h.cfg.BodyLimit = 128
			request(h, targetPath())
			e := s.ex[0]
			if e.Closed != "bound" || e.Class != "answered" || e.Cause != "exchange_bound" || e.Response.Body != nil || e.Response.WireBody != nil || e.MaskingUnconfirmed {
				t.Fatal(e)
			}
			want := int64(len(data))
			if coding == "identity" {
				want = 128
			}
			if e.Response.BodyBytes != want {
				t.Fatal(e.Response.BodyBytes, want)
			}
		})
	}
}
func TestLateRunningAndConnectAttribution(t *testing.T) {
	calls := 0
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
	request(h, targetPath())
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "running", Segment: "1123456789abcdef"}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	if calls != 1 || len(s.ref) != 1 || len(s.ref[0].Running) != 1 || s.ref[0].Running[0] != "running" {
		t.Fatal(calls, s.ref)
	}
	r := httptest.NewRequest("CONNECT", "upstream.invalid:443", nil)
	w, _ := serve(t, h, r)
	if w.Code != 421 || s.ref[1].Invocation != "" || s.ref[1].Running[0] != "running" || calls != 1 {
		t.Fatal(s.ref, calls)
	}
}
func TestIdentityMismatchBoundAndCallCount(t *testing.T) {
	for index, body := range []string{"wrong", "pql-fake-api-identity-1"} {
		t.Run(fmt.Sprintf("body%d", index), func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.Body = io.NopCloser(strings.NewReader(body))
				return a, nil
			})
			h.origin.Scheme = "http"
			h.origin.Host = "127.0.0.1:1"
			if body == "wrong" {
				if err := h.Identity(context.Background(), "identity"); err == nil || err.Error() != "fake API identity mismatch" {
					t.Fatal(err)
				}
			} else {
				h.cfg.BodyLimit = 4
				if err := h.Identity(context.Background(), "identity"); err == nil || err.Error() != "fake API identity body bound" {
					t.Fatal(err)
				}
				if s.ex[0].Closed != "bound" {
					t.Fatal(s.ex)
				}
			}
			h.cfg.RequestLimit = 1
			if err := h.Identity(context.Background(), "identity"); err == nil {
				t.Fatal("request bound returned success")
			}
			if len(s.faults) != 1 || s.faults[0] != "recording_bound" {
				t.Fatal(s.faults)
			}
		})
	}
}

func TestPacingReleasesBeforeSubjectWrite(t *testing.T) {
	h, s := fixture(t, answer)
	h.cfg.Pacing = 10 * time.Millisecond
	writing, release := make(chan struct{}), make(chan struct{})
	w := &heldWriter{header: make(http.Header), writing: writing, release: release}
	done := make(chan struct{})
	go func() {
		r := httptest.NewRequest("GET", targetPath(), nil)
		r.Host = h.cfg.Address
		h.ServeHTTP(w, r)
		close(done)
	}()
	awaitValue(t, writing)
	var once sync.Once
	defer once.Do(func() { close(release) })
	second := make(chan struct{})
	go func() { request(h, targetPath()); close(second) }()
	select {
	case <-second:
	case <-time.After(time.Second):
		t.Fatal("subject write holds pacing")
	}
	once.Do(func() { close(release) })
	awaitValue(t, done)
	if len(s.ex) != 2 {
		t.Fatal(s.ex)
	}
}

type heldWriter struct {
	header  http.Header
	writing chan struct{}
	release <-chan struct{}
}

func (w *heldWriter) Header() http.Header { return w.header }
func (*heldWriter) WriteHeader(int)       {}
func (w *heldWriter) Write(b []byte) (int, error) {
	close(w.writing)
	select {
	case <-w.release:
		return len(b), nil
	case <-time.After(10 * time.Second):
		return 0, errors.New("writer release timed out")
	}
}

type failedExchangeSink struct {
	observations
	invocation string
}

func (*failedExchangeSink) Exchange(Exchange) error { return errors.New("sink failure") }
func (s *failedExchangeSink) Fault(id, cause string) error {
	s.invocation = id
	return s.observations.Fault(id, cause)
}
func TestSinkFaultNamesInvocationImmediately(t *testing.T) {
	s := &failedExchangeSink{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	if h.Err() == nil || s.invocation != "one" || len(s.faults) != 1 || s.faults[0] != "sink failure" {
		t.Fatal(h.Err(), s.invocation, s.faults)
	}
	if err := h.Stop(); err == nil {
		t.Fatal("lost sink error")
	}
}
