package relay

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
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

func TestEmptyPlaybackClassFault(t *testing.T) {
	s := &observations{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234", Mode: "replay"}, roundTrip(answer), s, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) { return &Response{Status: 200}, nil }))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	w, _ := serve(t, h, httptest.NewRequest("GET", targetPath(), nil))
	if w.Code != 502 || h.Err() == nil || len(s.ex) != 1 || s.ex[0].Class != "remote-failed" {
		t.Fatal(w.Code, h.Err(), s.ex)
	}
	if err := h.Stop(); err == nil {
		t.Fatal("missing playback fault")
	}
}

func TestRefusalSocketHeaderAndWholeTarget(t *testing.T) {
	for _, closed := range []bool{false, true} {
		t.Run(fmt.Sprint(closed), func(t *testing.T) {
			h, s := roundFixture(t, Config{}, Invocation{}, answer)
			target, want, rule := "/unknown", 400, "QL29"
			if closed {
				if err := h.Close("one", testSegment); err != nil {
					t.Fatal(err)
				}
				target, want, rule = targetPath(), 409, "QL34"
			}
			target += "?q=" + strings.Repeat("x", 70000)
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
			if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
				t.Fatal(err)
			}
			done := make(chan error, 1)
			go func() {
				_, err := io.WriteString(c, "GET "+target+" HTTP/1.1\r\nHost: "+h.cfg.Address+"\r\nX-Large: "+strings.Repeat("x", 70000)+"\r\nConnection: close\r\n\r\n")
				done <- err
			}()
			r, err := http.ReadResponse(bufio.NewReader(c), nil)
			if err != nil {
				t.Fatal(err)
			}
			if r.StatusCode != want {
				t.Fatal(r.StatusCode)
			}
			if err := r.Body.Close(); err != nil {
				t.Fatal(err)
			}
			if err := awaitValue(t, done); err != nil {
				t.Fatal(err)
			}
			if err := h.Stop(); err != nil {
				t.Fatal(err)
			}
			if len(s.ref) != 1 || s.ref[0].Rule != rule || s.ref[0].Status != want || len(s.ref[0].RawHeaders) != 65536 || s.ref[0].Request.Target != target {
				t.Fatal("refusal lost bounded headers or whole target")
			}
		})
	}
}

func TestOversizedRelativeQuery(t *testing.T) {
	h, s := roundFixture(t, Config{}, Invocation{}, answer)
	r := httptest.NewRequest("GET", targetPath()+"/items?q=x", nil)
	r.Header.Set("X-Large", strings.Repeat("x", 70000))
	w, _ := serve(t, h, r)
	if w.Code != 431 || len(s.ex) != 1 || s.ex[0].Request.Target != "items?q=x" {
		t.Fatal("wrong 431 target", w.Code)
	}
}

type deadlineCapture struct {
	*httptest.ResponseRecorder
	last time.Time
}

func (w *deadlineCapture) SetWriteDeadline(at time.Time) error { w.last = at; return nil }
func TestNormalReturnClearsWriteDeadline(t *testing.T) {
	h, _ := roundFixture(t, Config{}, Invocation{}, answer)
	w := &deadlineCapture{ResponseRecorder: httptest.NewRecorder()}
	_, aborted := serve(t, h, httptest.NewRequest("GET", targetPath(), nil), w)
	if aborted || !w.last.IsZero() {
		t.Fatal("normal return kept write deadline", w.last)
	}
}

func TestBlankLinesAfterBody(t *testing.T) {
	h, s := roundFixture(t, Config{}, Invocation{}, answer)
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
	if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	first := "POST " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nContent-Length: 4\r\n\r\nbody\r\n\r\n"
	second := "GET " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nX-Large: " + strings.Repeat("x", 70000) + "\r\n\r\n"
	third := "GET " + targetPath() + " HTTP/1.1\r\nHost: " + h.cfg.Address + "\r\nConnection: close\r\n\r\n"
	done := make(chan error, 1)
	go func() { _, err := io.WriteString(c, first+second+third); done <- err }()
	reader := bufio.NewReader(c)
	for _, want := range []int{200, 431, 200} {
		r, err := http.ReadResponse(reader, nil)
		if err != nil {
			t.Fatal(err)
		}
		if r.StatusCode != want {
			t.Fatal(r.StatusCode, want)
		}
		if _, err := io.Copy(io.Discard, r.Body); err != nil {
			t.Fatal(err)
		}
		if err := r.Body.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err := awaitValue(t, done); err != nil {
		t.Fatal(err)
	}
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if len(s.ex) != 3 || string(s.ex[1].RawHeaders) != second[:65536] || string(s.ex[2].RawHeaders) != third {
		t.Fatal("pipeline capture drifted")
	}
}

type deadlineEOF struct{ ctx context.Context }

func (r deadlineEOF) Read([]byte) (int, error) {
	select {
	case <-r.ctx.Done():
		return 0, io.EOF
	case <-time.After(10 * time.Second):
		return 0, errors.New("deadline never cancelled body")
	}
}
func TestDeadlineEOFIsBound(t *testing.T) {
	h, s := roundFixture(t, Config{Whole: 20 * time.Millisecond}, Invocation{}, func(r *http.Request) (*http.Response, error) {
		response := okResponse(r)
		response.Body = io.NopCloser(deadlineEOF{r.Context()})
		return response, nil
	})
	serve(t, h, httptest.NewRequest("GET", targetPath(), nil))
	if len(s.ex) != 1 || s.ex[0].Closed != "bound" || s.ex[0].Cause != "exchange_bound" || s.ex[0].Response == nil || s.ex[0].Response.Body != nil || s.ex[0].Class != "answered" {
		t.Fatal(s.ex)
	}
}

func TestScopedFaultDoesNotPoisonNextClose(t *testing.T) {
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), &observations{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	h.reportFor("one", errors.New("synthetic_handover"))
	if err := h.Close("one", testSegment); err == nil {
		t.Fatal("missing scoped close error")
	}
	if err := h.Open(Invocation{ID: "two", Segment: "fedcba9876543210"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Close("two", "fedcba9876543210"); err != nil {
		t.Fatalf("scoped fault poisoned next close: %v", err)
	}
	if h.Err() == nil {
		t.Fatal("grade lost fault history")
	}
}
