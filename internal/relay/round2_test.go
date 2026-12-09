package relay

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func roundFixture(t *testing.T, c Config, inv Invocation, fn roundTrip) (*Handler, *observations) {
	t.Helper()
	if c.Origin == "" {
		c.Origin = "https://upstream.invalid"
	}
	c.Prefix = testPrefix
	c.Address = "127.0.0.1:1234"
	c.BasePath = "/v1"
	s := &observations{}
	h, err := NewHandler(c, fn, s, nil)
	if err != nil {
		t.Fatal(err)
	}
	inv.ID = "one"
	inv.Segment = testSegment
	if err := h.Open(inv); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := h.Stop(); err != nil {
			t.Error(err)
		}
	})
	return h, s
}
func TestDeclaredAuthorizationValues(t *testing.T) {
	for _, name := range []string{"Authorization", "Proxy-Authorization"} {
		for _, row := range []struct {
			name, value, state, class string
			calls                     int
		}{
			{"empty", "", "absent", "answered", 1}, {"scheme", "bEaReR", "absent", "answered", 1}, {"supplied", "Bearer pql-synthetic-key", "supplied", "answered", 1},
			{"caseSpaces", "bEaReR   pql-synthetic-key", "supplied", "answered", 1},
			{"emptyOWS", " Bearer ", "absent", "answered", 1},
			{"wrongScheme", "Token pql-synthetic-key", "other", "foreign", 0}, {"bareSupplied", "pql-synthetic-key", "other", "foreign", 0}, {"foreignToken", "sk-foreign-personal-token-0123456789", "other", "foreign", 0},
		} {
			t.Run(strings.ReplaceAll(name, "-", "")+row.name, func(t *testing.T) {
				calls := 0
				h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "KEY", Location: "header", Name: name, Scheme: "Bearer", Secret: true, Values: []string{"pql-synthetic-key"}}}}, Invocation{Given: true}, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
				r := httptest.NewRequest("GET", targetPath(), nil)
				r.Header.Set(name, row.value)
				serve(t, h, r)
				if len(s.ex) != 1 || s.ex[0].Class != row.class || s.ex[0].Credentials[0].State != row.state || calls != row.calls {
					t.Fatal(s.ex, calls)
				}
			})
		}

	}
}
func TestUndeclaredSingleTokenAuthorization(t *testing.T) {
	for _, name := range []string{"Authorization", "Proxy-Authorization"} {
		for i, value := range []string{"", "bEaReR", "Basic", "Concealed", "Digest", "DPoP", "GNAP", "HOBA", "Mutual", "Negotiate", "OAuth", "PrivateToken", "SCRAM-SHA-1", "SCRAM-SHA-256", "vapid", "pql-synthetic-key", "pql-synthetic-bad", "sk-foreign-personal-token-0123456789", "u"} {
			t.Run(fmt.Sprintf("%svalue%d", strings.ReplaceAll(name, "-", ""), i), func(t *testing.T) {
				calls := 0
				h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", Location: "header", Name: "X-User", Values: []string{"u"}}, {Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{}, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
				r := httptest.NewRequest("GET", targetPath(), nil)
				r.Header.Set(name, value)
				serve(t, h, r)
				foreign := i >= 17
				if (s.ex[0].Class == "foreign") != foreign || (calls == 0) != foreign {
					t.Fatal(value, s.ex, calls)
				}
			})
		}

	}
}
func TestRawDeclaredCookieAndScopedQuery(t *testing.T) {
	for _, row := range []struct{ name, location, value, class string }{
		{"cookieGood", "cookie", "key=pql-synthetic-key; other=ordinary", "answered"}, {"cookieMalformed", "cookie", "key=\"broken; other=ordinary", "foreign"},
		{"queryGood", "query", "key=pql-synthetic-key", "answered"}, {"queryOtherBad", "query", "key=pql-synthetic-key&other=%zz", "answered"}, {"querySemicolon", "query", "key=pql-synthetic-key;other=%zz", "answered"}, {"queryBadValue", "query", "key=%zz", "foreign"}, {"queryForeignDuplicate", "query", "key=pql-synthetic-key;key=other", "foreign"},
	} {
		t.Run(row.name, func(t *testing.T) {
			h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "KEY", Location: row.location, Name: "key", Secret: true, Values: []string{"pql-synthetic-key"}}}}, Invocation{}, answer)
			target := targetPath()
			if row.location == "query" {
				target += "?" + row.value
			}
			r := httptest.NewRequest("GET", target, nil)
			if row.location == "cookie" {
				r.Header.Set("Cookie", row.value)
			}
			serve(t, h, r)
			if s.ex[0].Class != row.class {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestBasicPairStatesAndNonBasicParts(t *testing.T) {
	for _, row := range []struct {
		name, user, key string
		foreign         bool
	}{{"supplied", "pql-synthetic-user", "pql-synthetic-key", false}, {"wrongUser", "other", "pql-synthetic-key", true}, {"canary", "other", "pql-synthetic-bad", false}} {
		t.Run(row.name, func(t *testing.T) {
			h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"pql-synthetic-user"}}, {Env: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true, Values: []string{"pql-synthetic-key"}, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Given: true}, answer)
			r := httptest.NewRequest("GET", targetPath(), nil)
			r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(row.user+":"+row.key)))
			serve(t, h, r)
			if (s.ex[0].Class == "foreign") != row.foreign {
				t.Fatal(s.ex)
			}
			if !row.foreign {
				state := "supplied"
				if row.name == "canary" {
					state = "canary_bad_key"
				}
				if s.ex[0].Credentials[1].State != state {
					t.Fatal(s.ex)
				}
			}
			// A foreign value must remain the worst state regardless of later headers.
			r.Header.Add("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("wrong:foreign")))
			r.Header.Add("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte("pql-synthetic-user:pql-synthetic-key")))
			serve(t, h, r)
			if s.ex[1].Credentials[0].State != "other" || s.ex[1].Credentials[1].State != "other" {
				t.Fatal(s.ex)
			}
		})
	}
	h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "X-User", Values: []string{"u"}}, {Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}}}}, Invocation{Given: true}, answer)
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-User", "u")
	r.Header.Set("X-Key", "pql-synthetic-key")
	serve(t, h, r)
	if s.ex[0].Class != "answered" || s.ex[0].Credentials[0].State != "supplied" || s.ex[0].Credentials[1].State != "supplied" {
		t.Fatal(s.ex)
	}
	r.Header.Del("X-Key")
	serve(t, h, r)
	if s.ex[1].Credentials[1].State != "absent" {
		t.Fatal(s.ex)
	}
}

type pacingBody struct {
	io.Reader
	end func()
}

func (b *pacingBody) Read(p []byte) (int, error) {
	n, e := b.Reader.Read(p)
	if e == io.EOF {
		b.end()
	}
	return n, e
}
func (*pacingBody) Close() error { return nil }
func TestConcurrentPacingThroughBodyEnd(t *testing.T) {
	var mu sync.Mutex
	var starts, ends []time.Time
	h, s := roundFixture(t, Config{Pacing: 50 * time.Millisecond}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		mu.Lock()
		starts = append(starts, time.Now())
		mu.Unlock()
		a := okResponse(r)
		a.Body = &pacingBody{Reader: strings.NewReader("ok"), end: func() { time.Sleep(30 * time.Millisecond); mu.Lock(); ends = append(ends, time.Now()); mu.Unlock() }}
		return a, nil
	})
	var wg sync.WaitGroup
	for range 4 {
		wg.Add(1)
		go func() { defer wg.Done(); request(h, targetPath()) }()
	}
	wg.Wait()
	sort.Slice(starts, func(i, j int) bool { return starts[i].Before(starts[j]) })
	sort.Slice(ends, func(i, j int) bool { return ends[i].Before(ends[j]) })
	for i := 1; i < len(starts); i++ {
		if gap := starts[i].Sub(ends[i-1]); gap < 50*time.Millisecond {
			t.Errorf("request %d gap %v, want at least 50ms", i, gap)
		}
	}
	if len(s.ex) != 4 {
		t.Fatal(s.ex)
	}
}

func listenRelay(t *testing.T, h *Handler) string {
	t.Helper()
	l, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	h.cfg.Address = l.Addr().String()
	server := NewServer(Bounds{ReadHeader: 10 * time.Second}, h)
	done := make(chan error, 1)
	go func() { done <- server.Serve(h.HeaderListener(l)) }()
	t.Cleanup(func() {
		if err := h.Stop(); err != nil {
			t.Error(err)
		}
		if err := server.Close(); err != nil {
			t.Error(err)
		}
		if err := awaitValue(t, done); !errors.Is(err, http.ErrServerClosed) {
			t.Error(err)
		}
	})
	return "http://" + l.Addr().String()
}
func TestSubjectReadDeadlineEndsWithBody(t *testing.T) {
	h, s := roundFixture(t, Config{Idle: 100 * time.Millisecond, Whole: 2 * time.Second}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		select {
		case <-r.Context().Done():
			return nil, r.Context().Err()
		case <-time.After(300 * time.Millisecond):
			return answer(r)
		}
	})
	address := listenRelay(t, h)
	client := &http.Client{Timeout: 3 * time.Second}
	a, err := client.Get(address + targetPath())
	if err != nil {
		t.Fatal(err)
	}
	b, err := io.ReadAll(a.Body)
	if err != nil {
		t.Fatal(err)
	}
	if err := a.Body.Close(); err != nil {
		t.Fatal(err)
	}
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	if a.StatusCode != 200 || string(b) != "ok" || len(s.ex) != 1 || s.ex[0].Class != "answered" || s.ex[0].Closed != "completed" || len(s.faults) != 0 {
		t.Fatal(a.StatusCode, string(b), s.ex, s.faults)
	}
}
func TestRealSocketCloseAndAbandonment(t *testing.T) {
	for _, kind := range []string{"close", "abandon"} {
		t.Run(kind, func(t *testing.T) {
			entered := make(chan struct{})
			h, s := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) {
				close(entered)
				awaitValue(t, r.Context().Done())
				return nil, r.Context().Err()
			})
			address := listenRelay(t, h)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			req, err := http.NewRequestWithContext(ctx, "GET", address+targetPath(), nil)
			if err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				a, err := (&http.Client{Timeout: 3 * time.Second}).Do(req)
				if a != nil {
					err = errors.Join(err, a.Body.Close())
				}
				done <- err
			}()
			select {
			case <-entered:
			case <-time.After(3 * time.Second):
				t.Fatal("upstream not entered")
			}
			want := "cut_by_engine"
			if kind == "abandon" {
				want = "abandoned"
				cancel()
			} else if err := h.Close("one", testSegment); err != nil {
				t.Fatal(err)
			}
			select {
			case err := <-done:
				if err == nil {
					t.Error("aborted request returned without error")
				}
			case <-time.After(3 * time.Second):
				t.Fatal("subject stuck")
			}
			awaitExchanges(t, s, 1)
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			if len(s.ex) != 1 || s.ex[0].Closed != want || s.ex[0].Response != nil || len(s.faults) != 0 {
				t.Fatal(s.ex, s.faults)
			}
		})
	}
}
func TestHeaderSectionBounds(t *testing.T) {
	var calls atomic.Int32
	h, s := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) { calls.Add(1); return answer(r) })
	address := listenRelay(t, h)
	for _, size := range []int{65536, 65537, 70000, 1<<20 + 100} {
		c, err := net.DialTimeout("tcp", strings.TrimPrefix(address, "http://"), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		if err := c.SetDeadline(time.Now().Add(3 * time.Second)); err != nil {
			t.Fatal(err)
		}
		prefix := "GET " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nX-Large: "
		suffix := "\r\nConnection: close\r\n\r\n"
		raw := prefix + strings.Repeat("x", size-len(prefix)-len(suffix)) + suffix
		_, writeErr := io.WriteString(c, raw)
		response, readErr := http.ReadResponse(bufio.NewReader(c), nil)
		if size >= 1<<20 && response != nil {
			t.Fatal("unreadable headers received status", response.StatusCode)
		}
		if size < 1<<20 {
			if writeErr != nil || readErr != nil {
				t.Fatal(writeErr, readErr)
			}
			want := 200
			if size > 65536 {
				want = 431
			}
			if response.StatusCode != want {
				t.Fatal(response.StatusCode, want)
			}
			if err := response.Body.Close(); err != nil {
				t.Fatal(err)
			}
		}
		if err := c.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if calls.Load() != 1 || len(s.ex) != 3 || len(s.ref) != 0 || h.UnreadableHeaders() != 1 {
		t.Fatalf("calls=%d exchanges=%d refusals=%d unreadable=%d", calls.Load(), len(s.ex), len(s.ref), h.UnreadableHeaders())
	}
	for _, e := range s.ex[1:] {
		if e.Class != "injected" || e.Response.Status != 431 || e.Closed != "bound" || e.Cause != "exchange_bound" || !e.RequestTruncated || headerSize(e.Request.Headers) > 65536 || e.Request.Body != nil {
			t.Fatal("431 exchange not bounded")
		}
	}
}
func TestResponseHeaderBound(t *testing.T) {
	for _, size := range []int{65536, 65537} {
		t.Run(fmt.Sprintf("bytes%d", size), func(t *testing.T) {
			h, s := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.Header.Set("X-Large", strings.Repeat("x", size-len("HTTP/1.1 200 OK\r\nX-Large: \r\n\r\n")))
				return a, nil
			})
			_, aborted := serve(t, h, httptest.NewRequest("GET", targetPath(), nil))
			if size > 65536 {
				if !aborted || s.ex[0].Closed != "bound" || s.ex[0].Cause != "exchange_bound" || s.ex[0].Response != nil || s.ex[0].Class != "remote-failed" {
					t.Fatal(s.ex)
				}
			} else if aborted || s.ex[0].Class != "answered" {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestWireCutGzipBound(t *testing.T) {
	var compressed bytes.Buffer
	z := gzip.NewWriter(&compressed)
	data := make([]byte, 4096)
	for i := range data {
		data[i] = byte((i*73 + i/7) % 251)
	}
	if _, err := z.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := z.Close(); err != nil {
		t.Fatal(err)
	}
	if compressed.Len() <= 128 {
		t.Fatal("fixture did not cross wire bound")
	}
	h, s := roundFixture(t, Config{BodyLimit: 128}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		a := okResponse(r)
		a.Header.Set("Content-Encoding", "gzip")
		a.Body = io.NopCloser(bytes.NewReader(compressed.Bytes()))
		return a, nil
	})
	request(h, targetPath())
	e := s.ex[0]
	if e.Closed != "bound" || e.Cause != "exchange_bound" || e.MaskingUnconfirmed || e.Response.BodyBytes != 128 || e.Response.Body != nil || e.Response.WireBody != nil {
		t.Fatal(e)
	}
}
func TestDiscoveryAfterCloseAndRedirectBoundary(t *testing.T) {
	h, s := roundFixture(t, Config{}, Invocation{Discovery: true}, answer)
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Host = "wrong.invalid"
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 503 || w.Body.String() != "pql: discovery makes no API call" || len(s.ref) != 1 || s.ref[0].Rule != "QL44" {
		t.Fatal(w, s.ref)
	}
	for _, row := range []struct{ name, location string }{{"escapedSlash", "/v1%2fadmin"}, {"escapedDot", "/v1/%2e%2e/items"}, {"rawDot", "../items"}} {
		t.Run(row.name, func(t *testing.T) {
			h, s := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.StatusCode = 302
				a.Header.Set("Location", row.location)
				return a, nil
			})
			w := request(h, targetPath())
			if w.Header().Get("Location") != row.location || s.ex[0].OriginalLocation != row.location || s.ex[0].RewrittenLocation != "" {
				t.Fatal(w, s.ex)
			}
		})
	}
}
func TestCanaryConcurrentAndFailedFirst(t *testing.T) {
	for _, failed := range []bool{false, true} {
		t.Run(fmt.Sprint(failed), func(t *testing.T) {
			var calls atomic.Int32
			entered, release := make(chan struct{}), make(chan struct{})
			var releaseOnce sync.Once
			defer releaseOnce.Do(func() { close(release) })
			h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Given: true, Stimulus: "canary_bad_key", Command: "list"}, func(r *http.Request) (*http.Response, error) {
				if calls.Add(1) == 1 {
					close(entered)
					awaitValue(t, release)
				}
				if failed {
					return nil, errors.New("dial refused")
				}
				a := okResponse(r)
				a.StatusCode = 403
				return a, nil
			})
			canaryWaiting := make(chan struct{}, 1)
			h.canaryWaitHook = func() { canaryWaiting <- struct{}{} }
			send := func() {
				r := httptest.NewRequest("POST", targetPath(), strings.NewReader("pql-synthetic-bad"))
				serve(t, h, r)
			}
			done := make(chan struct{}, 2)
			go func() { send(); done <- struct{}{} }()
			awaitValue(t, entered)
			waiting := make(chan struct{})
			go func() {
				r := httptest.NewRequest("POST", targetPath(), strings.NewReader("pql-synthetic-bad"))
				r.Body = io.NopCloser(&notifyingEOF{Reader: strings.NewReader("pql-synthetic-bad"), done: waiting})
				serve(t, h, r)
				done <- struct{}{}
			}()
			awaitValue(t, waiting)
			awaitValue(t, canaryWaiting)
			releaseOnce.Do(func() { close(release) })
			for range 2 {
				select {
				case <-done:
				case <-time.After(3 * time.Second):
					t.Fatal("canary stuck")
				}
			}
			send()
			if calls.Load() != 1 || len(s.ex) != 3 {
				t.Fatal(calls.Load(), s.ex)
			}
			want := 403
			if failed {
				want = 401
			}
			injected := 0
			for _, e := range s.ex {
				if e.Class == "injected" {
					injected++
					if e.Response.Status != want {
						t.Fatal(e)
					}
				}
			}
			if !failed {
				for _, e := range s.ex {
					if e.Ordinal == 1 && (e.Response == nil || e.Response.Status != 403 || e.Class == "injected") {
						t.Fatal("first canary lost upstream status")
					}
				}
			}
			if injected != 2 {
				t.Fatal(s.ex)
			}
		})
	}
}
func TestPlainHTTPRequiresIdentity(t *testing.T) {
	calls := 0
	h, s := roundFixture(t, Config{Origin: "http://127.0.0.1:1"}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		calls++
		a := okResponse(r)
		if r.URL.Path == "/.well-known/pql-fake-api-identity" {
			a.Body = io.NopCloser(strings.NewReader("pql-fake-api-identity-1"))
		}
		return a, nil
	})
	w := request(h, targetPath())
	if calls != 0 || w.Code != 503 || len(s.ex) != 0 || len(s.faults) != 1 || h.Err() == nil {
		t.Fatal(calls, w)
	}
	h.mu.Lock()
	h.fault = nil
	h.mu.Unlock()
	if err := h.Identity(context.Background(), "identity"); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	if calls != 2 || s.ex[len(s.ex)-1].Class != "answered" {
		t.Fatal(calls, s.ex)
	}
}

func TestCanceledReplayAndCanaryWaitClosure(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		for _, ending := range []string{"engine", "subject", "whole"} {
			t.Run(mode+ending, func(t *testing.T) {
				entered := make(chan struct{})
				cfg := Config{Mode: mode, Whole: 150 * time.Millisecond, Credentials: []Credential{{Env: "KEY", Location: "header", Name: "X-Key", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}
				h, s := roundFixture(t, cfg, Invocation{Stimulus: "canary_bad_key", Command: "list"}, answer)
				if mode == "replay" {
					h.playback = playbackFunc(func(ctx context.Context, _ string, _ Request, _ []State) (*Response, error) {
						close(entered)
						awaitValue(t, ctx.Done())
						return nil, ctx.Err()
					})
				} else {
					h.canaryPending["list"] = make(chan struct{})
					// Wait until the complete request has reached the canary wait.
					// EOF notification is too early: readLimited still checks
					// cancellation before accepting the body as complete.
					var enteredOnce sync.Once
					h.canaryWaitHook = func() { enteredOnce.Do(func() { close(entered) }) }
				}
				ctx, cancel := context.WithCancel(context.Background())
				defer cancel()
				r := httptest.NewRequest("GET", targetPath(), strings.NewReader("pql-synthetic-bad")).WithContext(ctx)
				done := make(chan bool, 1)
				go func() { _, aborted := serve(t, h, r); done <- aborted }()
				awaitValue(t, entered)
				want := "bound"
				if ending == "engine" {
					want = "cut_by_engine"
					if err := h.Close("one", testSegment); err != nil {
						t.Fatal(err)
					}
				} else if ending == "subject" {
					want = "abandoned"
					cancel()
				}
				select {
				case aborted := <-done:
					if !aborted {
						t.Fatal("canceled exchange wrote a response")
					}
				case <-time.After(3 * time.Second):
					t.Fatal("canceled request hung")
				}
				if len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.ex[0].Closed != want || s.ex[0].Response != nil {
					t.Fatal(s.ex)
				}
			})
		}
	}
}
func TestIdentityPacingCancellation(t *testing.T) {
	h, s := roundFixture(t, Config{Origin: "http://127.0.0.1:1", Pacing: time.Second}, Invocation{}, answer)
	h.next = time.Now().Add(time.Second)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := h.Identity(ctx, "identity"); !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
	if len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.ex[0].Closed != "cut_by_engine" {
		t.Fatal(s.ex)
	}
}

type timingSink struct {
	observations
	ownOpen, ownClose, upOpen, upClose time.Duration
}

func (s *timingSink) Interval(_ string, _ int64, open bool, at time.Duration) error {
	if open {
		s.upOpen = at
	} else {
		s.upClose = at
	}
	return nil
}
func (s *timingSink) OwnInterval(_ string, _ int64, open bool, at time.Duration) error {
	if open {
		s.ownOpen = at
	} else {
		s.ownClose = at
	}
	return nil
}
func TestPacingInsideOutstanding(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Pacing: 40 * time.Millisecond}, roundTrip(answer), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	request(h, targetPath())
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if s.ownClose-s.ownOpen < 30*time.Millisecond || s.upOpen > s.ownOpen || s.upClose < s.upOpen || s.ex[1].Own != s.ownClose-s.ownOpen {
		t.Fatal(s.ownOpen, s.ownClose, s.upOpen, s.upClose, s.ex)
	}
}
func TestNonSecretPartDoesNotSupplyKey(t *testing.T) {
	h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "X-User", Values: []string{"u"}}, {Env: "KEY", Location: "header", Name: "X-Key", Secret: true, Values: []string{"pql-synthetic-key"}}}}, Invocation{Given: true}, func(r *http.Request) (*http.Response, error) { a := okResponse(r); a.StatusCode = 401; return a, nil })
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-User", "u")
	serve(t, h, r)
	if s.ex[0].Class != "answered" {
		t.Fatal(s.ex)
	}
}

type notifyingEOF struct {
	io.Reader
	done chan struct{}
	once sync.Once
}

func (r *notifyingEOF) Read(p []byte) (int, error) {
	n, err := r.Reader.Read(p)
	if err == io.EOF {
		r.once.Do(func() { close(r.done) })
	}
	return n, err
}
func awaitExchanges(t *testing.T, s *observations, n int) {
	t.Helper()
	deadline := time.NewTimer(3 * time.Second)
	defer deadline.Stop()
	tick := time.NewTicker(time.Millisecond)
	defer tick.Stop()
	for {
		s.mu.Lock()
		size := len(s.ex)
		s.mu.Unlock()
		if size >= n {
			return
		}
		select {
		case <-deadline.C:
			t.Fatal("exchange did not settle")
		case <-tick.C:
		}
	}
}

func TestBasicCanaryBodyAndClosedPortAdmission(t *testing.T) {
	calls := 0
	h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Values: []string{"pql-synthetic-user"}}, {Env: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Stimulus: "canary_bad_key", Given: true}, func(r *http.Request) (*http.Response, error) {
		calls++
		a := okResponse(r)
		a.StatusCode = 403
		return a, nil
	})
	body := "Basic " + base64.StdEncoding.EncodeToString([]byte("pql-synthetic-user:pql-synthetic-bad"))
	serve(t, h, httptest.NewRequest("POST", targetPath(), strings.NewReader(body)))
	if calls != 1 || s.ex[0].Class != "answered" {
		t.Fatal(calls, s.ex)
	}
	if err := h.Open(Invocation{ID: "closed", Segment: "1123456789abcdef", Stimulus: "closed_port"}); err != nil {
		t.Fatal(err)
	}
}
func TestAbsoluteRequestKeepsInvocation(t *testing.T) {
	h, s := roundFixture(t, Config{}, Invocation{}, answer)
	r := httptest.NewRequest("GET", "http://127.0.0.1:1234"+targetPath(), nil)
	w, _ := serve(t, h, r)
	if w.Code != 421 || len(s.ref) != 1 || s.ref[0].Invocation != "one" || s.ref[0].Rule != "QL29" {
		t.Fatal(w, s.ref)
	}
}
func TestReplayErrorVocabulary(t *testing.T) {
	for _, hook := range []bool{false, true} {
		t.Run(fmt.Sprint(hook), func(t *testing.T) {
			s := &observations{}
			h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Mode: "replay"}, roundTrip(answer), s, nil)
			if err != nil {
				t.Fatal(err)
			}
			if hook {
				h.playback = playbackFunc(func(context.Context, string, Request, []State) (*Response, error) {
					return nil, errors.New("playback failed")
				})
			}
			if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
				t.Fatal(err)
			}
			request(h, targetPath())
			if err := h.Stop(); err == nil {
				t.Fatal("missing relay fault")
			}
			if len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.ex[0].Closed != "failed" || s.ex[0].Response != nil || len(s.faults) != 1 {
				t.Fatal(s.ex, s.faults)
			}
		})
	}
}

func TestSplitPartIsNotBasicPair(t *testing.T) {
	h, s := roundFixture(t, Config{Credentials: []Credential{{Env: "USER", PartOf: "KEY", Location: "header", Name: "X-User", Values: []string{"u"}}, {Env: "KEY", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true, Values: []string{"pql-synthetic-key"}}}}, Invocation{Given: true}, answer)
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-User", "u")
	r.Header.Set("Authorization", "Basic pql-synthetic-key")
	serve(t, h, r)
	if s.ex[0].Class != "answered" || s.ex[0].Credentials[0].State != "supplied" || s.ex[0].Credentials[1].State != "supplied" {
		t.Fatal(s.ex)
	}
}

type closedDeadlineWriter struct{ *httptest.ResponseRecorder }

func (closedDeadlineWriter) SetReadDeadline(time.Time) error  { return net.ErrClosed }
func (closedDeadlineWriter) SetWriteDeadline(time.Time) error { return net.ErrClosed }
func TestClosedConnectionDeadlineIsBenign(t *testing.T) {
	h, s := roundFixture(t, Config{}, Invocation{}, answer)
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Host = h.cfg.Address
	w := closedDeadlineWriter{httptest.NewRecorder()}
	_, aborted := serve(t, h, r, w)
	if aborted {
		t.Fatal("closed deadline aborted")
	}
	if err := h.Err(); err != nil || len(s.ex) != 1 || len(s.faults) != 0 {
		t.Fatal(err, s.ex, s.faults)
	}
}

type joinedDeadlineWriter struct {
	*httptest.ResponseRecorder
	entered, release chan struct{}
	once             sync.Once
}

func (w *joinedDeadlineWriter) SetWriteDeadline(deadline time.Time) error {
	if !deadline.IsZero() && time.Until(deadline) <= 0 {
		w.once.Do(func() { close(w.entered) })
		select {
		case <-w.release:
		case <-time.After(10 * time.Second):
			return errors.New("deadline release timed out")
		}
	}
	return nil
}
func TestDeadlineCallbackJoinsBeforeBarrier(t *testing.T) {
	entered := make(chan struct{})
	w := &joinedDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), entered: make(chan struct{}), release: make(chan struct{})}
	h, _ := roundFixture(t, Config{}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		close(entered)
		awaitValue(t, r.Context().Done())
		// The upstream sees the same cancellation as the deadline callback.
		// Returning first would let the handler stop the callback before it
		// runs, so hold the upstream until the callback has been entered.
		awaitValue(t, w.entered)
		return nil, r.Context().Err()
	})
	var once sync.Once
	defer once.Do(func() { close(w.release) })
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Host = h.cfg.Address
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if p := recover(); p != nil && p != http.ErrAbortHandler {
				t.Errorf("handler panic: %v", p)
			}
		}()
		h.ServeHTTP(w, r)
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("upstream not entered")
	}
	barrier := make(chan error, 1)
	go func() { barrier <- h.Close("one", testSegment) }()
	select {
	case <-w.entered:
	case <-time.After(3 * time.Second):
		t.Fatal("deadline callback not entered")
	}
	select {
	case err := <-barrier:
		t.Fatalf("barrier passed running callback: %v", err)
	case <-time.After(100 * time.Millisecond):
	}
	once.Do(func() { close(w.release) })
	select {
	case err := <-barrier:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("barrier did not join")
	}
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("handler did not return")
	}
}
