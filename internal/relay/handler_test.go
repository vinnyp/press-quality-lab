package relay

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/x509"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync"
	"testing"
	"time"
)

var initialLoopbackOnly = loopbackOnly

func TestMain(m *testing.M) {
	if !scriptedLoopback {
		loopbackOnly = true
	}
	os.Exit(m.Run())
}
func TestBuildLoopbackConstant(t *testing.T) {
	if initialLoopbackOnly != scriptedLoopback {
		t.Fatal("build loopback guard")
	}
}

type observations struct {
	mu            sync.Mutex
	ex            []Exchange
	ref           []Refusal
	faults        []string
	intervals     int
	intervalTimes []time.Duration
}

func (s *observations) Exchange(e Exchange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ex = append(s.ex, e)
	return nil
}
func (s *observations) Refusal(r Refusal) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.ref = append(s.ref, r)
	return nil
}
func (s *observations) Interval(_ string, _ int64, _ bool, at time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.intervals++
	s.intervalTimes = append(s.intervalTimes, at)
	return nil
}
func (s *observations) OwnInterval(_ string, _ int64, _ bool, _ time.Duration) error { return nil }
func (s *observations) Fault(_, c string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.faults = append(s.faults, c)
	return nil
}

type roundTrip func(*http.Request) (*http.Response, error)

func (f roundTrip) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

const testPrefix = "0123456789abcdef0123456789abcdef"
const testSegment = "0123456789abcdef"

func fixture(t *testing.T, fn roundTrip) (*Handler, *observations) {
	t.Helper()
	s := &observations{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", BasePath: "/v1", Prefix: testPrefix, Address: "127.0.0.1:1234"}, fn, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment, Given: true}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Stop(); err != nil {
			t.Error(err)
		}
	})
	return h, s
}
func okResponse(_ *http.Request) *http.Response {
	return &http.Response{StatusCode: 200, Header: make(http.Header), Body: io.NopCloser(strings.NewReader("ok"))}
}
func answer(r *http.Request) (*http.Response, error) { return okResponse(r), nil }
func request(h *Handler, target string) (w *httptest.ResponseRecorder) {
	defer func() {
		if p := recover(); p != nil && p != http.ErrAbortHandler {
			panic(p)
		}
	}()
	r := httptest.NewRequest("GET", target, nil)
	r.Host = "127.0.0.1:1234"
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return w
}
func TestVettingTwins(t *testing.T) {
	base := "/" + testPrefix + "/" + testSegment
	for _, row := range []struct {
		name, target, host, method string
		status                     int
	}{
		{"accepted", base + "/items", "127.0.0.1:1234", "GET", 200},
		{"host", base + "/items", "other.invalid", "GET", 421},
		{"absolute", "http://127.0.0.1:1234" + base + "/items", "127.0.0.1:1234", "GET", 421},
		{"connect", base, "127.0.0.1:1234", "CONNECT", 421},
		{"dot", base + "/%2e%2e/items", "127.0.0.1:1234", "GET", 400},
		{"slash_safe", base + "/a%2fb", "127.0.0.1:1234", "GET", 200},
		{"backslash", base + "/a%5cb", "127.0.0.1:1234", "GET", 400},
		{"double_slash", base + "/%252f", "127.0.0.1:1234", "GET", 400},
		{"double_backslash", base + "/%255c", "127.0.0.1:1234", "GET", 400},
		{"raw_backslash", base + "/a\\b", "127.0.0.1:1234", "GET", 400},
		{"double", base + "/%252e%252e", "127.0.0.1:1234", "GET", 400},
		{"neighbor", "/" + testPrefix + "/0123456789abcdee/a", "127.0.0.1:1234", "GET", 400},
		{"outside", "/other", "127.0.0.1:1234", "GET", 400},
		{"at", base + "/" + userinfoAt + "evil.invalid", "127.0.0.1:1234", "GET", 200},
		{"slashes", base + "//evil.invalid", "127.0.0.1:1234", "GET", 200},
	} {
		t.Run(row.name, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				calls++
				if r.URL.Host != "upstream.invalid" || r.Host != "upstream.invalid" {
					t.Error("escaped origin")
				}
				return answer(r)
			})
			if got := request(h, base+"/items").Code; got != 200 {
				t.Fatal("control", got)
			}
			r := httptest.NewRequest(row.method, row.target, nil)
			r.Host = row.host
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != row.status {
				t.Fatalf("status %d, want %d", w.Code, row.status)
			}
			wantCalls := 1
			if row.status == 200 {
				wantCalls++
			}
			if calls != wantCalls {
				t.Fatalf("calls %d, want %d", calls, wantCalls)
			}
			if row.status != 200 && (len(s.ref) != 1 || s.ref[0].Rule != "QL29") {
				t.Fatalf("refusals %#v", s.ref)
			}
		})
	}
}
func TestForwardingAndRedirectTwins(t *testing.T) {
	for _, row := range []struct {
		location string
		rewrite  bool
	}{
		{"/v1/items", true}, {"https://upstream.invalid/v1/items?q=x", true}, {"../items", false}, {"../../items", false},
		{"/v1-admin", false}, {"//other.invalid/v1/items", false}, {"http://upstream.invalid/v1/items", false}, {"https://upstream.invalid:444/v1/items", false}, {"https://user" + userinfoAt + "upstream.invalid/v1/items", false},
	} {
		t.Run(strings.NewReplacer("/", "_", ":", "_").Replace(row.location), func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				if r.Header.Get("X-Hop") != "" || r.Header.Get("Accept-Encoding") != "gzip, identity" {
					t.Error("forwarded headers", r.Header)
				}
				a := okResponse(r)
				a.StatusCode = 302
				a.Header.Set("Location", row.location)
				a.Header.Set("Connection", "X-Hop")
				a.Header.Set("X-Hop", "discard")
				return a, nil
			})
			r := httptest.NewRequest("GET", "/"+testPrefix+"/"+testSegment+"/dir/item", nil)
			r.Host = h.cfg.Address
			r.Header.Set("Connection", "X-Hop")
			r.Header.Set("X-Hop", "discard")
			r.Header.Set("Accept-Encoding", "br")
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 302 || len(s.ex) != 1 {
				t.Fatal("redirect followed or missing", w.Code)
			}
			location := w.Header().Get("Location")
			if row.rewrite != strings.HasPrefix(location, "http://127.0.0.1:1234/"+testPrefix) {
				t.Fatal("Location", location)
			}
			if !row.rewrite && location != row.location {
				t.Fatal(location)
			}
			if w.Header().Get("X-Hop") != "" {
				t.Fatal("response hop header")
			}
			if s.ex[0].OriginalLocation != row.location || len(s.ex[0].Request.OriginalEncoding) != 1 {
				t.Fatal("missing original values")
			}
		})
	}
}
func TestCredentialLocationsAllValues(t *testing.T) {
	for _, loc := range []string{"header", "query", "cookie"} {
		t.Run(loc, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				calls++
				a := okResponse(r)
				a.StatusCode = 401
				return a, nil
			})
			h.cfg.Credentials = []Credential{{Secret: true, Env: "SYNTHETIC", Location: loc, Name: "X-Api-Key", Values: []string{"pql-synthetic-good"}}}
			h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
			for _, foreign := range []bool{false, true} {
				r := httptest.NewRequest("GET", "/"+testPrefix+"/"+testSegment+"/items", nil)
				r.Host = h.cfg.Address
				values := []string{"pql-synthetic-good"}
				if foreign {
					values = append(values, "pql-synthetic-other")
				}
				for _, value := range values {
					switch loc {
					case "header":
						r.Header.Add("X-Api-Key", value)
					case "query":
						q := r.URL.Query()
						q.Add("X-Api-Key", value)
						r.URL.RawQuery = q.Encode()
						r.RequestURI = r.URL.RequestURI()
					case "cookie":
						r.AddCookie(&http.Cookie{Name: "X-Api-Key", Value: value})
					}
				}
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				want := 401
				class := "remote-refused"
				if foreign {
					want = 403
					class = "foreign"
				}
				if w.Code != want || s.ex[len(s.ex)-1].Class != class {
					t.Fatalf("status %d exchange %#v", w.Code, s.ex)
				}
			}
			if calls != 1 {
				t.Fatal("foreign forwarded", calls)
			}
		})
	}
}
func TestDerivedAndUndeclaredCredentials(t *testing.T) {
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		if r.Header.Get("Authorization") == "" {
			a.Header.Set("Session", "pql-synthetic-session")
		} else {
			a.StatusCode = 401
		}
		return a, nil
	})
	h.cfg.ResponseHeaders = []string{"Session"}
	h.cfg.Credentials = []Credential{{Env: "SESSION", Location: "header", Name: "Authorization", Values: []string{"pql-synthetic-key"}}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	base := "/" + testPrefix + "/" + testSegment
	request(h, base)
	r := httptest.NewRequest("GET", base, nil)
	r.Host = h.cfg.Address
	r.Header.Set("Authorization", "pql-synthetic-session")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 || s.ex[1].Class != "remote-refused" || s.ex[1].Cause != "derived_credential_refused" {
		t.Fatalf("derived %#v", s.ex)
	}
	r.Header.Set("Proxy-Authorization", "Basic unknown")
	w = httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 403 || s.ex[2].Class != "foreign" {
		t.Fatal("undeclared header forwarded")
	}
}
func TestBoundsAndEncoding(t *testing.T) {
	for _, row := range []struct {
		name, coding, body string
		bound, uncertain   bool
	}{
		{"control", "identity", "small", false, false}, {"size", "identity", strings.Repeat("x", 33), true, false}, {"brotli", "br", "small", false, true}, {"gzip_invalid", "gzip", "small", false, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.Header.Set("Content-Encoding", row.coding)
				a.Body = io.NopCloser(strings.NewReader(row.body))
				return a, nil
			})
			h.cfg.BodyLimit = 32
			request(h, "/"+testPrefix+"/"+testSegment)
			e := s.ex[0]
			if e.Class != "answered" || e.Response.Status != 200 || e.MaskingUnconfirmed != row.uncertain || (e.Closed == "bound") != row.bound {
				t.Fatalf("exchange %#v", e)
			}
			if row.bound && e.Response.Body != nil {
				t.Fatal("cut body retained")
			}
		})
	}
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write(bytes.Repeat([]byte("x"), 1024)); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	h, s := fixture(t, answer)
	h.cfg.BodyLimit = 64
	r := httptest.NewRequest("POST", "/"+testPrefix+"/"+testSegment, bytes.NewReader(b.Bytes()))
	r.Host = h.cfg.Address
	r.Header.Set("Content-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 413 || s.ex[0].Class != "injected" || s.ex[0].MaskingUnconfirmed {
		t.Fatalf("decoded bound %#v", s.ex)
	}
}
func TestLateAndBetweenCallRefusals(t *testing.T) {
	h, s := fixture(t, answer)
	base := "/" + testPrefix + "/" + testSegment
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	if request(h, base).Code != 409 || len(s.ref) != 1 || s.ref[0].Rule != "QL34" {
		t.Fatal("late", s.ref)
	}
	seg := "1123456789abcdef"
	if err := h.Open(Invocation{ID: "start", Segment: seg, Server: "server"}); err != nil {
		t.Fatal(err)
	}
	request(h, "/"+testPrefix+"/"+seg)
	if err := h.Close("start", seg); err != nil {
		t.Fatal(err)
	}
	if request(h, "/"+testPrefix+"/"+seg).Code != 409 || s.ref[1].Server != "server" {
		t.Fatal("between calls", s.ref)
	}
	if err := h.Open(Invocation{ID: "tool", Segment: seg, Server: "server", Tool: true}); err != nil {
		t.Fatal(err)
	}
	if request(h, "/"+testPrefix+"/"+seg).Code != 200 {
		t.Fatal("tool not attributed")
	}
	if s.ex[len(s.ex)-1].Invocation != "tool" {
		t.Fatal("attribution")
	}
}
func TestPacingAndGradeBound(t *testing.T) {
	times := []time.Time{}
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) { times = append(times, time.Now()); return answer(r) })
	h.cfg.Pacing = 25 * time.Millisecond
	h.cfg.RequestLimit = 2
	base := "/" + testPrefix + "/" + testSegment
	request(h, base)
	request(h, base)
	request(h, base)
	if len(times) != 2 || times[1].Sub(times[0]) < 25*time.Millisecond {
		t.Fatal("pacing", times)
	}
	if len(s.faults) != 1 || s.faults[0] != "recording_bound" || s.intervals != 6 {
		t.Fatalf("bound or intervals %#v", s)
	}
}
func TestLoopbackDialGuard(t *testing.T) {
	b := Bounds{Dial: time.Second}
	d := controlledDialer(b)
	if err := d.Control("tcp4", "192.0.2.1:443", nil); err == nil {
		t.Fatal("non-loopback allowed")
	}
	if err := d.Control("tcp4", "127.0.0.1:443", nil); err != nil {
		t.Fatal(err)
	}
	if err := d.Control("tcp4", "0.0.0.0:443", nil); err == nil {
		t.Fatal("unspecified allowed")
	}
}
func TestTricklingUpstreamWholeBound(t *testing.T) {
	upstream := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(200)
		for i := 0; i < 50; i++ {
			if _, err := w.Write([]byte("x")); err != nil {
				return
			}
			if err := http.NewResponseController(w).Flush(); err != nil {
				return
			}
			select {
			case <-r.Context().Done():
				return
			case <-time.After(10 * time.Millisecond):
			}
		}
	}))
	defer upstream.Close()
	tr, err := NewTransport(Bounds{Dial: time.Second, Idle: time.Second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	tr.TLSClientConfig.RootCAs = x509.NewCertPool()
	tr.TLSClientConfig.RootCAs.AddCert(upstream.Certificate())
	s := &observations{}
	h, err := NewHandler(Config{Origin: upstream.URL, Prefix: testPrefix, Address: "127.0.0.1:1234", Whole: 60 * time.Millisecond}, tr, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	request(h, "/"+testPrefix+"/"+testSegment)
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > time.Second || len(s.ex) != 1 || s.ex[0].Closed != "bound" || s.ex[0].Response == nil || s.ex[0].Class != "answered" {
		t.Fatalf("bound %#v", s.ex)
	}
}

type playbackFunc func(context.Context, string, Request, []State) (*Response, error)

func (f playbackFunc) Match(c context.Context, i string, r Request, s []State) (*Response, error) {
	return f(c, i, r, s)
}
func TestReplayMatchesBeforeInjection(t *testing.T) {
	h, s := fixture(t, answer)
	h.cfg.Mode = "replay"
	h.segments[testSegment].inv.Stimulus = "key_unset"
	h.playback = playbackFunc(func(context.Context, string, Request, []State) (*Response, error) { return nil, nil })
	request(h, "/"+testPrefix+"/"+testSegment)
	if s.ex[0].Class != "unmatched" {
		t.Fatal(s.ex)
	}
}

func TestInjectedArms(t *testing.T) {
	for _, row := range []struct {
		stimulus string
		statuses []int
		classes  []string
		calls    int
	}{
		{"key_unset", []int{401, 401}, []string{"injected", "injected"}, 0},
		{"injected_429", []int{429, 401}, []string{"injected", "answered"}, 1},
		{"injected_5xx", []int{503, 401}, []string{"injected", "answered"}, 1},
		{"canary_bad_key", []int{401, 401}, []string{"answered", "injected"}, 1},
	} {
		t.Run(row.stimulus, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				calls++
				a := okResponse(r)
				a.StatusCode = 401
				return a, nil
			})
			h.cfg.Credentials = []Credential{{Env: "SYNTHETIC", Location: "header", Name: "X-Api-Key", BadValues: []string{"pql-synthetic-bad"}}}
			h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
			h.segments[testSegment].inv.Stimulus = row.stimulus
			for i, want := range row.statuses {
				r := httptest.NewRequest("GET", "/"+testPrefix+"/"+testSegment, nil)
				r.Host = h.cfg.Address
				r.Header.Set("X-Api-Key", "pql-synthetic-bad")
				w := httptest.NewRecorder()
				h.ServeHTTP(w, r)
				if w.Code != want || s.ex[i].Class != row.classes[i] {
					t.Fatalf("request %d: %d %#v", i, w.Code, s.ex)
				}
				if i == 0 && (want == 429 || want == 503) && w.Header().Get("Retry-After") != "1" {
					t.Fatal("missing retry delay")
				}
			}
			if calls != row.calls {
				t.Fatal("forward count", calls)
			}
		})
	}
}
func TestIdentityDirectLiteralAndBound(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/.well-known/pql-fake-api-identity" || r.Header.Get("Authorization") != "" {
			t.Error("identity request", r)
		}
		if _, err := w.Write([]byte("pql-fake-api-identity-1")); err != nil {
			t.Error(err)
		}
	}))
	defer upstream.Close()
	t.Setenv("HTTP_PROXY", "http://127.0.0.1:1")
	tr, err := NewTransport(Bounds{Dial: time.Second, ResponseHeader: time.Second}, nil)
	if err != nil {
		t.Fatal(err)
	}
	defer tr.CloseIdleConnections()
	s := &observations{}
	h, err := NewHandler(Config{Origin: upstream.URL, Prefix: testPrefix, Credentials: []Credential{{Values: []string{"pql-synthetic-value"}}}}, tr, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Identity(context.Background(), "identity"); err != nil {
		t.Fatal(err)
	}
	if len(s.ex) != 1 || s.ex[0].Class != "answered" {
		t.Fatal(s.ex)
	}
	h.origin.Host = "192.0.2.1:443"
	if err := h.Identity(context.Background(), "identity"); err == nil || err.Error() != "identity requires a literal loopback HTTP origin" {
		t.Fatal("non-loopback guard", err)
	}
	h.origin.Host = "localhost:443"
	if err := h.Identity(context.Background(), "identity"); err == nil || err.Error() != "identity requires a literal loopback HTTP origin" {
		t.Fatal("hostname guard", err)
	}
}
func TestCloseCancelsOutstandingAndBarrier(t *testing.T) {
	entered := make(chan struct{})
	h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
		close(entered)
		awaitValue(t, r.Context().Done())
		return nil, r.Context().Err()
	})
	done := make(chan struct{})
	go func() { request(h, "/"+testPrefix+"/"+testSegment); close(done) }()
	awaitValue(t, entered)
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	awaitValue(t, done)
	if len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.intervals != 2 {
		t.Fatalf("barrier %#v", s)
	}
}
func TestRequestGzipEvidenceAndAbsoluteBody(t *testing.T) {
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	if _, err := z.Write([]byte("https://elsewhere.invalid pql-synthetic-value")); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	h, s := fixture(t, answer)
	r := httptest.NewRequest("POST", "/"+testPrefix+"/"+testSegment, bytes.NewReader(b.Bytes()))
	r.Host = h.cfg.Address
	r.Header.Set("Content-Encoding", "gzip")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if len(s.ex) != 1 || string(s.ex[0].Request.Body) != "https://elsewhere.invalid pql-synthetic-value" || s.ex[0].MaskingUnconfirmed || s.ex[0].Cause != "" {
		t.Fatal(s.ex)
	}
}

func TestDerivedResponseBodyPointer(t *testing.T) {
	h, s := fixture(t, answer)
	h.cfg.ResponseBodies = []string{"/sessions/*/value"}
	h.learnBody([]byte(`{"sessions":[{"value":"pql-synthetic-session"}]}`))
	h.cfg.Credentials = []Credential{{Env: "SESSION", Location: "header", Name: "Authorization", Scheme: "Bearer"}}
	h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
	r := httptest.NewRequest("GET", "/"+testPrefix+"/"+testSegment, nil)
	r.Host = h.cfg.Address
	r.Header.Set("Authorization", "Bearer pql-synthetic-session")
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 200 || s.ex[0].Credentials[0].State != "derived" {
		t.Fatal(s.ex)
	}
}
func TestPacingStartsAfterResponseEnds(t *testing.T) {
	ended := time.Time{}
	calls := 0
	h, _ := fixture(t, func(r *http.Request) (*http.Response, error) {
		calls++
		if calls == 2 && time.Since(ended) < 20*time.Millisecond {
			t.Error("pacing began at request start")
		}
		time.Sleep(30 * time.Millisecond)
		ended = time.Now()
		return answer(r)
	})
	h.cfg.Pacing = 20 * time.Millisecond
	request(h, "/"+testPrefix+"/"+testSegment)
	request(h, "/"+testPrefix+"/"+testSegment)
}

func TestCanaryAnywhereAndForms(t *testing.T) {
	for _, body := range []string{"pql-synthetic-abcdefghijklmnop", `pql\u002dsynthetic\u002dabcdefghijklmnop`, "pql-synthetic-abc\n defghijklmnop", "abcdefghijklmnop"} {
		t.Run(body, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				calls++
				a := okResponse(r)
				a.StatusCode = 403
				return a, nil
			})
			h.cfg.Credentials = []Credential{{Env: "SYNTHETIC", Location: "header", Name: "X-Api-Key", BadValues: []string{"pql-synthetic-abcdefghijklmnop"}, Secret: true, Prefix: "pql-synthetic-", Alphabet: "base64url"}}
			h.wholeForms = wholeCredentialForms(h.cfg.Credentials)
			h.badForms = credentialForms(h.cfg.Credentials, true)
			h.segments[testSegment].inv.Stimulus = "canary_bad_key"
			r := httptest.NewRequest("POST", "/"+testPrefix+"/"+testSegment, strings.NewReader(body))
			r.Host = h.cfg.Address
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != 403 || calls != 1 || s.ex[0].Class != "answered" {
				t.Fatalf("canary %#v calls %d", s.ex, calls)
			}
		})
	}
}

// userinfoAt is the user-information separator of a URL, kept out of the
// literals so the repository scan does not read synthetic URLs as emails.
const userinfoAt = "@"
