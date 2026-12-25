package relay

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

// This reader models bytes already sent by a CLI before its process group
// ended, but delivered to the relay only after cancellation.
type closingSubjectBody struct {
	once    sync.Once
	entered chan struct{}
	after   <-chan struct{}
	end     error
	expired <-chan struct{}
}

func (b *closingSubjectBody) Read(p []byte) (int, error) {
	b.once.Do(func() { close(b.entered) })
	select {
	case <-b.after:
	case <-b.expired:
		return 0, &net.DNSError{IsTimeout: true}
	}
	if b.expired != nil {
		select {
		case <-b.expired:
			return 0, &net.DNSError{IsTimeout: true}
		default:
		}
	}
	return copy(p, "finished"), b.end
}
func (*closingSubjectBody) Close() error { return nil }

// QL34: body completion and refusal follow the invocation window in live and replay.
func TestSubjectEOFAtClose(t *testing.T) {
	for _, name := range []string{"during_read", "canceled_before_read", "short_body", "abandoned"} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
			body := &closingSubjectBody{entered: make(chan struct{}), after: h.segments[testSegment].ctx.Done(), end: io.EOF}
			r := httptest.NewRequest("POST", targetPath(), nil)
			r.Host = "127.0.0.1:1234"
			r.Body = body
			w := &eofSubjectWriter{ResponseRecorder: httptest.NewRecorder(), interrupted: make(chan struct{}), readExpired: make(chan struct{})}
			body.after = w.interrupted
			body.expired = w.readExpired
			cancel := func() {}
			if name == "short_body" {
				body.end = io.ErrUnexpectedEOF
			}
			if name == "abandoned" || name == "canceled_before_read" {
				var ctx context.Context
				ctx, cancel = context.WithCancel(r.Context())
				defer cancel()
				r = r.WithContext(ctx)
			}
			done := make(chan bool, 1)
			go func() {
				defer func() {
					p := recover()
					if p != nil && p != http.ErrAbortHandler {
						panic(p)
					}
					done <- p == http.ErrAbortHandler
				}()
				h.serveHTTP(w, r, func() {
					if name == "canceled_before_read" {
						h.segments[testSegment].cancel()
						cancel()
					}
				})
			}()
			if name != "canceled_before_read" {
				awaitValue(t, body.entered)
				if name == "abandoned" {
					cancel()
				} else if err := h.Close("one", testSegment); err != nil {
					t.Fatal(err)
				}
			}
			awaitValue(t, done)
			if calls != 0 {
				t.Fatal("closed request forwarded")
			}
			if name == "short_body" {
				if len(s.ex) != 0 || len(s.ref) != 1 || !s.ref[0].Incomplete || s.ref[0].Rule != "QL34" || s.ref[0].Status != 0 || s.ref[0].Truncated || string(s.ref[0].Request.Body) != "finished" {
					t.Fatalf("ex=%+v ref=%+v", s.ex, s.ref)
				}
			} else {
				closed := "cut_by_engine"
				if name == "abandoned" {
					closed = "abandoned"
				}
				if len(s.ref) != 0 || len(s.ex) != 1 || s.ex[0].Class != "remote-failed" || s.ex[0].Closed != closed || s.ex[0].Response != nil || string(s.ex[0].Request.Body) != "finished" {
					t.Fatalf("ex=%+v ref=%+v", s.ex, s.ref)
				}
			}
		})
	}
}

type eofSubjectWriter struct {
	*httptest.ResponseRecorder
	interrupted chan struct{}
	once        sync.Once
	readOnce    sync.Once
	readExpired chan struct{}
}

func (w *eofSubjectWriter) SetReadDeadline(at time.Time) error {
	if !at.IsZero() && !at.After(time.Now()) {
		w.readOnce.Do(func() { close(w.readExpired) })
	}
	return nil
}
func (w *eofSubjectWriter) SetWriteDeadline(at time.Time) error {
	if !at.IsZero() && !at.After(time.Now()) {
		w.once.Do(func() { close(w.interrupted) })
	}
	return nil
}

// Deadline callbacks are real, short configured bounds. Channels synchronize
// every transition; a timeout is never used to infer that Close is waiting.
type subjectDeadlineWriter struct {
	*httptest.ResponseRecorder
	mu      sync.Mutex
	timer   *time.Timer
	expired chan struct{}
	once    sync.Once
}

func (w *subjectDeadlineWriter) SetReadDeadline(at time.Time) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.timer != nil {
		w.timer.Stop()
	}
	if !at.IsZero() {
		w.timer = time.AfterFunc(time.Until(at), func() { w.once.Do(func() { close(w.expired) }) })
	}
	return nil
}
func (*subjectDeadlineWriter) SetWriteDeadline(time.Time) error { return nil }

type lateSubjectBody struct {
	entered chan struct{}
	after   <-chan struct{}
	expired <-chan struct{}
	end     error
	first   bool
}

func (b *lateSubjectBody) Read(p []byte) (int, error) {
	if !b.first {
		b.first = true
		return copy(p, "early_"), nil
	}
	close(b.entered)
	select {
	case <-b.after:
		return copy(p, "synthetic_late_secret"), b.end
	case <-b.expired:
		return 0, &net.DNSError{IsTimeout: true}
	}
}
func (*lateSubjectBody) Close() error { return nil }

func assertRefusalScan(t *testing.T, f Refusal, leak, bound bool) {
	t.Helper()
	data, err := json.Marshal(f)
	if err != nil {
		t.Fatal(err)
	}
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil), LeakMasker: livemask.New([]livemask.Credential{{Value: "synthetic_late_secret"}}, nil)})
	if err != nil {
		t.Fatal(err)
	}
	if err = store.Observe(&relaywire.Refusal{Record: data}); err != nil {
		t.Fatal(err)
	}
	result, err := store.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	if result.RequestLeak != leak || result.ScanBound != bound {
		t.Fatalf("leak=%v bound=%v want %v %v", result.RequestLeak, result.ScanBound, leak, bound)
	}
}

// QL34: body completion and refusal follow the invocation window in live and replay.
func TestSubjectDrainAfterClose(t *testing.T) {
	for _, name := range []string{"cli_short", "idle", "whole", "grade"} {
		t.Run(name, func(t *testing.T) {
			cfg := Config{}
			inv := Invocation{}
			if name == "idle" {
				cfg.Idle = 20 * time.Millisecond
			}
			if name == "whole" {
				cfg.Whole = 20 * time.Millisecond
			}
			h, s := roundFixture(t, cfg, inv, func(*http.Request) (*http.Response, error) {
				t.Error("unfinished request forwarded")
				return nil, io.ErrUnexpectedEOF
			})
			w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
			release := make(chan struct{})
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.ErrUnexpectedEOF}
			r := httptest.NewRequest("POST", targetPath(), nil)
			r.Host = "127.0.0.1:1234"
			r.ContentLength = 1000
			r.Body = b
			done := make(chan struct{})
			go func() {
				defer close(done)
				defer func() {
					if p := recover(); p != nil && p != http.ErrAbortHandler {
						panic(p)
					}
				}()
				h.ServeHTTP(w, r)
			}()
			awaitValue(t, b.entered)
			closed := make(chan error, 1)
			reported := make(chan int, 1)
			go func() {
				err := h.Close("one", testSegment)
				reported <- len(s.ref)
				closed <- err
			}()
			// Cancellation follows the actual Close transition and refusal reservation.
			awaitValue(t, h.segments[testSegment].ctx.Done())
			select {
			case err := <-closed:
				t.Fatalf("barrier passed before body: %v", err)
			default:
			}
			if name == "grade" {
				if err := h.Stop(); err != nil {
					t.Fatal(err)
				}
			} else if name != "idle" && name != "whole" {
				close(release)
			}
			awaitValue(t, done)
			if err := awaitValue(t, closed); err != nil {
				t.Fatal(err)
			}
			if n := awaitValue(t, reported); n != 1 {
				t.Fatalf("Close acknowledged with %d refusals", n)
			}
			truncated := name == "idle" || name == "whole" || name == "grade"
			if len(s.ex) != 0 || len(s.ref) != 1 {
				t.Fatalf("ex=%+v ref=%+v", s.ex, s.ref)
			}
			f := s.ref[0]
			want := "early_synthetic_late_secret"
			if name == "idle" || name == "whole" || name == "grade" {
				want = "early_"
			}
			if !f.Incomplete || f.Rule != "QL34" || f.Status != 0 || f.Invocation != "one" || f.Truncated != truncated || string(f.Request.Body) != want {
				t.Fatalf("ref=%+v body=%q", f, f.Request.Body)
			}
			assertRefusalScan(t, f, !truncated, truncated)
		})
	}
}

func runSubject(h *Handler, w http.ResponseWriter, r *http.Request, started func()) <-chan struct{} {
	done := make(chan struct{})
	go func() {
		defer close(done)
		defer func() {
			if p := recover(); p != nil && p != http.ErrAbortHandler {
				panic(p)
			}
		}()
		h.serveHTTP(w, r, started)
	}()
	return done
}

func TestSubjectFraming(t *testing.T) {
	for _, name := range []string{"malformed_refusal", "malformed_incomplete", "short_refusal"} {
		t.Run(name, func(t *testing.T) {
			h, s := fixture(t, answer)
			wire := "POST " + targetPath() + " HTTP/1.1\r\nHost: 127.0.0.1:1234\r\nTransfer-Encoding: chunked\r\n\r\n15\r\nsynthetic_late_secret\r\nZZ\r\n"
			if name == "short_refusal" {
				wire = "POST " + targetPath() + " HTTP/1.1\r\nHost: 127.0.0.1:1234\r\nContent-Length: 100\r\n\r\nsynthetic_late_secret"
			}
			r, err := http.ReadRequest(bufio.NewReader(strings.NewReader(wire)))
			if err != nil {
				t.Fatal(err)
			}
			if name != "malformed_incomplete" {
				r.Host = "wrong.invalid"
			}
			awaitValue(t, runSubject(h, httptest.NewRecorder(), r, nil))
			if len(s.ref) != 1 {
				t.Fatalf("ref=%+v", s.ref)
			}
			if s.ref[0].Truncated != (name != "short_refusal") || s.ref[0].Incomplete != (name == "malformed_incomplete") {
				t.Errorf("ref=%+v", s.ref)
			}
			assertRefusalScan(t, s.ref[0], true, name != "short_refusal")
		})
	}
}

func TestSubjectWindowAndSize(t *testing.T) {
	for _, name := range []string{"cli", "tool", "engine", "server", "server_before", "size_before", "size_after", "size_server_after", "foreign", "injected"} {
		t.Run(name, func(t *testing.T) {
			inv := Invocation{}
			cfg := Config{}
			switch name {
			case "tool":
				inv.Tool = true
				inv.Server = "synthetic_server"
			case "engine":
				inv.Engine = true
			case "server", "server_before", "size_server_after":
				inv.Server = "synthetic_server"
			case "injected":
				inv.Stimulus = "injected_429"
			}
			if strings.HasPrefix(name, "size") {
				cfg.BodyLimit = 10
			}
			calls := 0
			h, s := roundFixture(t, cfg, inv, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
			release := make(chan struct{})
			w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.EOF}
			r := httptest.NewRequest("POST", targetPath(), nil)
			r.Host = "127.0.0.1:1234"
			r.Body = b
			if strings.HasPrefix(name, "size") {
				b.end = nil
			}
			if name == "foreign" {
				r.Header.Set("Authorization", "Bearer synthetic_foreign")
			}
			done := runSubject(h, w, r, nil)
			awaitValue(t, b.entered)
			closed := make(chan error, 1)
			if name != "size_before" && name != "server_before" {
				go func() { closed <- h.Close("one", testSegment) }()
				if !inv.Tool && !inv.Engine {
					awaitValue(t, h.segments[testSegment].ctx.Done())
				} else {
					// Taking the mutex observes the Close transition without using a delay.
					for {
						h.mu.Lock()
						active := h.segments[testSegment].active
						reserved := len(h.segments[testSegment].reads) != 0
						h.mu.Unlock()
						if !active {
							if reserved {
								t.Error("tool or engine window reserved an incomplete refusal")
							}
							break
						}
						time.Sleep(time.Millisecond)
					}
				}
			}
			close(release)
			awaitValue(t, done)
			if name == "server_before" {
				if err := h.Close("one", testSegment); err != nil {
					t.Fatal(err)
				}
			}
			if name != "size_before" && name != "server_before" {
				if err := awaitValue(t, closed); err != nil {
					t.Fatal(err)
				}
			}
			if name == "server" || name == "size_server_after" {
				wantBody := "early_synthetic_late_secret"
				if name == "size_server_after" {
					wantBody = "early_synt"
				}
				if calls != 0 || len(s.ex) != 0 || len(s.ref) != 1 || !s.ref[0].Incomplete || s.ref[0].Rule != "QL34" || s.ref[0].Status != 0 || s.ref[0].Truncated != (name == "size_server_after") || string(s.ref[0].Request.Body) != wantBody {
					t.Fatalf("calls=%d ex=%+v ref=%+v", calls, s.ex, s.ref)
				}
				return
			}
			if len(s.ref) != 0 || len(s.ex) != 1 {
				t.Fatalf("ref=%+v ex=%+v", s.ref, s.ex)
			}
			e := s.ex[0]
			switch name {
			case "tool", "engine", "server_before":
				if calls != 1 || e.Class != "answered" || string(e.Request.Body) != "early_synthetic_late_secret" {
					t.Fatalf("calls=%d ex=%+v", calls, e)
				}
			case "size_before", "size_after":
				if e.Response == nil || e.Response.Status != 413 || e.Closed != "bound" {
					t.Fatalf("ex=%+v", e)
				}
			case "foreign":
				if e.Response == nil || e.Response.Status != 403 || e.Class != "foreign" {
					t.Fatalf("ex=%+v", e)
				}
			case "injected":
				if e.Response == nil || e.Response.Status != 429 || e.Class != "injected" {
					t.Fatalf("ex=%+v", e)
				}
			case "cli":
				if calls != 0 || e.Response != nil || string(e.Request.Body) != "early_synthetic_late_secret" || e.Closed != "cut_by_engine" {
					t.Fatalf("ex=%+v", e)
				}
			}
		})
	}
}

type failedSubjectWriter struct{ *httptest.ResponseRecorder }

func (*failedSubjectWriter) SetWriteDeadline(time.Time) error {
	return errors.New("synthetic deadline failure")
}

func TestSubjectExitedReservation(t *testing.T) {
	s := &observations{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("POST", targetPath(), nil)
	r.Host = "127.0.0.1:1234"
	awaitValue(t, runSubject(h, &failedSubjectWriter{httptest.NewRecorder()}, r, nil))
	if err = h.Close("one", testSegment); err == nil {
		t.Fatal("missing deadline fault")
	}
	r = httptest.NewRequest("POST", targetPath(), nil)
	r.Host = "127.0.0.1:1234"
	awaitValue(t, runSubject(h, httptest.NewRecorder(), r, nil))
	done := make(chan error, 1)
	go func() { done <- h.Stop() }()
	if awaitValue(t, done) == nil {
		t.Fatal("missing stop fault")
	}
	if len(s.ref) != 1 {
		t.Fatal(s.ref)
	}
}

func TestSubjectGradeEOF(t *testing.T) {
	h, _ := fixture(t, answer)
	state := &subjectRead{}
	stop := func() {
		if err := h.Stop(); err != nil {
			t.Fatal(err)
		}
	}
	b, cut, err := h.readSubject(http.NewResponseController(httptest.NewRecorder()), &gradeEOFBody{stop}, time.Now().Add(time.Second), state)
	if err != nil || cut || !state.clean || string(b) != "complete" {
		t.Fatalf("body=%q cut=%v clean=%v err=%v", b, cut, state.clean, err)
	}
	// A reader with buffered bytes must still honor an already-ended grade.
	state = &subjectRead{}
	b, cut, err = h.readSubject(http.NewResponseController(httptest.NewRecorder()), strings.NewReader("buffered"), time.Now().Add(time.Second), state)
	if err == nil || !cut || len(b) != 0 {
		t.Fatalf("body=%q cut=%v err=%v", b, cut, err)
	}
}

func TestSubjectSocketClose(t *testing.T) {
	h, s := roundFixture(t, Config{Idle: 25 * time.Millisecond}, Invocation{}, answer)
	entered := make(chan struct{})
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if p := recover(); p != nil && p != http.ErrAbortHandler {
				panic(p)
			}
		}()
		h.serveHTTP(w, r, func() { close(entered) })
	}))
	defer server.Close()
	conn, err := net.Dial("tcp", strings.TrimPrefix(server.URL, "http://"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
			t.Error(err)
		}
	}()
	h.mu.Lock()
	h.cfg.Address = conn.RemoteAddr().String()
	h.mu.Unlock()
	if _, err = fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: %s\r\nContent-Length: 100\r\n\r\npartial", targetPath(), conn.RemoteAddr()); err != nil {
		t.Fatal(err)
	}
	awaitValue(t, entered)
	start := time.Now()
	closed := make(chan error, 1)
	go func() { closed <- h.Close("one", testSegment) }()
	if err = awaitValue(t, closed); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("close exceeded idle bound with margin: %s", elapsed)
	}
	if len(s.ref) != 1 || !s.ref[0].Incomplete || !s.ref[0].Truncated || string(s.ref[0].Request.Body) != "partial" {
		t.Fatalf("ref=%+v", s.ref)
	}
}

type gradeEOFBody struct{ cancel context.CancelFunc }

func (b *gradeEOFBody) Read(p []byte) (int, error) { b.cancel(); return copy(p, "complete"), io.EOF }

type blockedSubjectWriter struct {
	*httptest.ResponseRecorder
	entered chan struct{}
	release chan struct{}
}

func (w *blockedSubjectWriter) WriteHeader(code int) {
	close(w.entered)
	<-w.release
	w.ResponseRecorder.WriteHeader(code)
}

func TestSubjectServeRefusalOrder(t *testing.T) {
	for _, name := range []string{"entry", "incomplete", "server", "early_release"} {
		t.Run(name, func(t *testing.T) {
			h, s := fixture(t, answer)
			if name == "server" {
				h.segments[testSegment].inv.Server = "synthetic_server"
			}
			release := make(chan struct{})
			w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.ErrUnexpectedEOF}
			r := httptest.NewRequest("POST", targetPath()+"?first", nil)
			r.Host = "127.0.0.1:1234"
			r.Body = b
			if name == "server" {
				b.end = io.EOF
			}
			if name == "entry" {
				r.Host = "wrong.invalid"
			}
			var writer http.ResponseWriter = w
			blocked := &blockedSubjectWriter{ResponseRecorder: httptest.NewRecorder(), entered: make(chan struct{}), release: make(chan struct{})}
			if name == "early_release" {
				b.end = io.EOF
				r.Header.Set("Authorization", "Bearer synthetic_foreign")
				writer = blocked
			}
			first := runSubject(h, writer, r, nil)
			awaitValue(t, b.entered)
			if name == "early_release" {
				h.mu.Lock()
				h.closeReads(h.segments[testSegment])
				h.mu.Unlock()
				close(release)
			}
			if name == "early_release" {
				awaitValue(t, blocked.entered)
			}
			closed := make(chan error, 1)
			if name == "incomplete" || name == "server" {
				go func() { closed <- h.Close("one", testSegment) }()
				awaitValue(t, h.segments[testSegment].ctx.Done())
			}
			secondRequest := httptest.NewRequest("POST", targetPath()+"?second", nil)
			secondRequest.Host = "wrong.invalid"
			started := make(chan struct{})
			second := runSubject(h, httptest.NewRecorder(), secondRequest, func() { close(started) })
			awaitValue(t, started)
			if name == "entry" || name == "incomplete" || name == "server" {
				select {
				case <-second:
				case <-time.After(20 * time.Millisecond):
				}
				close(release)
			}
			if name == "early_release" {
				select {
				case <-second:
				case <-time.After(2 * time.Second):
					close(blocked.release)
					awaitValue(t, first)
					awaitValue(t, second)
					t.Fatal("second refusal did not complete before the blocked response was released")
				}
				close(blocked.release)
			} else {
				awaitValue(t, second)
			}
			awaitValue(t, first)
			if name == "incomplete" || name == "server" {
				if err := awaitValue(t, closed); err != nil {
					t.Fatal(err)
				}
			}
			if name == "early_release" {
				if len(s.ref) != 1 {
					t.Fatal(s.ref)
				}
				return
			}
			if len(s.ref) != 2 || !strings.HasSuffix(s.ref[0].Request.Target, "?first") || !strings.HasSuffix(s.ref[1].Request.Target, "?second") {
				t.Fatalf("ref=%+v", s.ref)
			}
		})
	}
}

type heldDeadlineWriter struct {
	*httptest.ResponseRecorder
	entered chan struct{}
	release chan struct{}
}

func (*heldDeadlineWriter) SetReadDeadline(time.Time) error { return nil }
func (w *heldDeadlineWriter) SetWriteDeadline(at time.Time) error {
	if !at.IsZero() && !at.After(time.Now()) {
		close(w.entered)
		<-w.release
	}
	return nil
}

func TestSubjectPostReadReservation(t *testing.T) {
	h, s := fixture(t, answer)
	release := make(chan struct{})
	w := &heldDeadlineWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
	b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: make(chan struct{}), end: io.ErrUnexpectedEOF}
	r := httptest.NewRequest("POST", targetPath()+"?first", nil)
	r.Host = "127.0.0.1:1234"
	r.Body = b
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	r = r.WithContext(ctx)
	first := runSubject(h, w, r, nil)
	awaitValue(t, b.entered)
	cancel()
	awaitValue(t, w.entered)
	close(release)
	deadline := time.Now().Add(time.Second)
	for {
		h.mu.Lock()
		finished := h.segments[testSegment].reads[0].finished
		h.mu.Unlock()
		if finished {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("read did not finish")
		}
		time.Sleep(time.Millisecond)
	}
	r = httptest.NewRequest("POST", targetPath()+"?second", nil)
	r.Host = "wrong.invalid"
	entered := make(chan struct{})
	second := runSubject(h, httptest.NewRecorder(), r, func() { close(entered) })
	awaitValue(t, entered)
	select {
	case <-second:
		t.Error("second refusal completed before the earlier read refusal was released")
	case <-time.After(20 * time.Millisecond):
	}
	close(w.release)
	awaitValue(t, first)
	awaitValue(t, second)
	if len(s.ref) != 2 || !strings.HasSuffix(s.ref[0].Request.Target, "?first") || !strings.HasSuffix(s.ref[1].Request.Target, "?second") {
		t.Fatalf("ref=%+v", s.ref)
	}
}

// QL34: body completion and refusal follow the invocation window in live and replay.
func TestSubjectWindowReadError(t *testing.T) {
	for _, window := range []string{"tool", "engine"} {
		t.Run(window, func(t *testing.T) {
			h, s := fixture(t, answer)
			h.segments[testSegment].inv.Tool = window == "tool"
			h.segments[testSegment].inv.Engine = window == "engine"
			release := make(chan struct{})
			w := &heldDeadlineWriter{httptest.NewRecorder(), make(chan struct{}), make(chan struct{})}
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: make(chan struct{}), end: &net.DNSError{IsTimeout: true}}
			r := httptest.NewRequest("POST", targetPath()+"?first", nil)
			r.Host = "127.0.0.1:1234"
			r.Body = b
			ctx, cancel := context.WithCancel(r.Context())
			defer cancel()
			r = r.WithContext(ctx)
			first := runSubject(h, w, r, nil)
			awaitValue(t, b.entered)
			cancel()
			awaitValue(t, w.entered)
			close(release)
			deadline := time.Now().Add(time.Second)
			for {
				h.mu.Lock()
				finished := h.refusalTail != nil
				h.mu.Unlock()
				if finished {
					break
				}
				if time.Now().After(deadline) {
					t.Fatal("read did not finish")
				}
				time.Sleep(time.Millisecond)
			}
			r = httptest.NewRequest("POST", targetPath()+"?second", nil)
			r.Host = "wrong.invalid"
			entered := make(chan struct{})
			second := runSubject(h, httptest.NewRecorder(), r, func() { close(entered) })
			awaitValue(t, entered)
			select {
			case <-second:
				t.Error("second refusal completed before the earlier read refusal was released")
			case <-time.After(20 * time.Millisecond):
			}
			close(w.release)
			awaitValue(t, first)
			awaitValue(t, second)
			if len(s.ref) != 2 || !strings.HasSuffix(s.ref[0].Request.Target, "?first") || !strings.HasSuffix(s.ref[1].Request.Target, "?second") {
				t.Fatalf("ref=%+v", s.ref)
			}

			if len(s.ex) != 0 || s.ref[0].Rule != "QL34" || !s.ref[0].Incomplete || !s.ref[0].Truncated {
				t.Fatalf("ex=%+v ref=%+v", s.ex, s.ref)
			}
			assertRefusalScan(t, s.ref[0], true, true)
		})
	}
}

type failedReadDeadlineWriter struct{ *httptest.ResponseRecorder }

func (*failedReadDeadlineWriter) SetReadDeadline(time.Time) error {
	return errors.New("synthetic read deadline failure")
}
func (*failedReadDeadlineWriter) SetWriteDeadline(time.Time) error { return nil }
func TestSubjectReadDeadlineFailure(t *testing.T) {
	for _, refused := range []bool{false, true} {
		name := "incomplete"
		if refused {
			name = "refusal"
		}
		t.Run(name, func(t *testing.T) {
			h, s := fixture(t, answer)
			r := httptest.NewRequest("POST", targetPath(), strings.NewReader("unread"))
			r.Host = "127.0.0.1:1234"
			if refused {
				r.Host = "wrong.invalid"
			}
			awaitValue(t, runSubject(h, &failedReadDeadlineWriter{httptest.NewRecorder()}, r, nil))
			if len(s.ref) != 1 || !s.ref[0].Truncated || s.ref[0].Incomplete == refused || len(s.ref[0].Request.Body) != 0 {
				t.Fatalf("ref=%+v", s.ref)
			}
			assertRefusalScan(t, s.ref[0], false, true)
		})
	}
}

// QL34: body completion and refusal follow the invocation window in live and replay.
func TestSubjectReplayBeforeClose(t *testing.T) {
	const whole = 2 * time.Second
	h, s := roundFixture(t, Config{Mode: "replay", Whole: whole}, Invocation{}, answer)
	entered := make(chan struct{})
	h.playback = playbackFunc(func(ctx context.Context, _ string, req Request, _ []State) (*Response, error) {
		if string(req.Body) != "finished" {
			t.Errorf("body=%q", req.Body)
		}
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	r := httptest.NewRequest("POST", targetPath(), strings.NewReader("finished"))
	r.Host = "127.0.0.1:1234"
	done := make(chan bool, 1)
	go func() { _, aborted := serve(t, h, r); done <- aborted }()
	// Match starts only after the complete CLI body has been read.
	awaitValue(t, entered)
	start := time.Now()
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	elapsed := time.Since(start)
	if !awaitValue(t, done) {
		t.Error("canceled exchange wrote a response")
	}
	if elapsed >= whole/2 {
		t.Errorf("Close took %v, want less than %v", elapsed, whole/2)
	}
	if len(s.ref) != 0 || len(s.ex) != 1 {
		t.Fatalf("ref=%+v ex=%+v", s.ref, s.ex)
	}
	e := s.ex[0]
	if e.Class != "remote-failed" || e.Closed != "cut_by_engine" || e.Response != nil || string(e.Request.Body) != "finished" {
		t.Fatalf("ex=%+v", e)
	}
}

// QL34: body completion and refusal follow the invocation window in live and replay.
func TestSubjectReplayAfterClose(t *testing.T) {
	for _, class := range []string{"foreign", "injected", "answered", "error", "unmatched"} {
		t.Run(class, func(t *testing.T) {
			matchErr := errors.New("synthetic playback decode failure")
			var h *Handler
			var s *observations
			if class == "error" {
				s = &observations{}
				var err error
				h, err = NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), s, nil)
				if err != nil {
					t.Fatal(err)
				}
				if err = h.Open(Invocation{ID: "one", Segment: testSegment, Given: true}); err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := h.Stop(); !errors.Is(err, matchErr) {
						t.Errorf("Stop=%v", err)
					}
				})
			} else {
				h, s = fixture(t, answer)
			}
			h.cfg.Mode = "replay"
			matched := false
			h.playback = playbackFunc(func(ctx context.Context, _ string, req Request, _ []State) (*Response, error) {
				matched = true
				if ctx.Err() != nil {
					t.Errorf("Match context canceled by Close: %v", ctx.Err())
				}
				if string(req.Body) != "early_synthetic_late_secret" {
					t.Errorf("body=%q", req.Body)
				}
				if class == "error" {
					return nil, matchErr
				}
				if class == "unmatched" {
					return nil, nil
				}
				code := 200
				if class == "foreign" {
					code = 403
				}
				if class == "injected" {
					code = 429
				}
				return &Response{Class: class, Status: code, Body: []byte("recorded"), Headers: make(http.Header)}, nil
			})
			release := make(chan struct{})
			w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.EOF}
			r := httptest.NewRequest("POST", targetPath(), nil)
			r.Host = "127.0.0.1:1234"
			r.Body = b
			// Injection wins even when the request also carries a foreign credential.
			if class == "foreign" || class == "injected" {
				r.Header.Set("Authorization", "Bearer synthetic_foreign")
			}
			done := runSubject(h, w, r, nil)
			awaitValue(t, b.entered)
			closed := make(chan error, 1)
			go func() { closed <- h.Close("one", testSegment) }()
			awaitValue(t, h.segments[testSegment].ctx.Done())
			close(release)
			awaitValue(t, done)
			if err := awaitValue(t, closed); class == "error" {
				if !errors.Is(err, matchErr) || !errors.Is(h.Err(), matchErr) || len(s.faults) != 1 || s.faults[0] != matchErr.Error() {
					t.Fatalf("Close=%v handler=%v faults=%v", err, h.Err(), s.faults)
				}
			} else if err != nil {
				t.Fatal(err)
			}
			if !matched || len(s.ref) != 0 || len(s.ex) != 1 {
				t.Fatalf("matched=%v ref=%+v ex=%+v", matched, s.ref, s.ex)
			}
			e := s.ex[0]
			if class == "answered" || class == "error" {
				if e.Class != "remote-failed" || e.Closed != "cut_by_engine" || e.Response != nil || w.Body.Len() != 0 {
					t.Fatalf("ex=%+v", e)
				}
			} else {
				code, body := 403, "pql: credential not supplied by the engine"
				if class == "injected" {
					code, body = 429, "recorded"
				}
				if class == "unmatched" {
					code, body = 503, "pql: not recorded"
				}
				if e.Class != class || e.Response == nil || e.Response.Status != code || string(e.Response.Body) != body || w.Code != code || w.Body.String() != body {
					t.Fatalf("ex=%+v response=%+v writer=%+v", e, e.Response, w.ResponseRecorder)
				}
			}
		})
	}
}

// A FIN ends an incomplete body without bounding its scan; a reset loses
// transport evidence and therefore bounds it.
func TestSubjectSocketMidBodyClose(t *testing.T) {
	for _, reset := range []bool{false, true} {
		name := "fin"
		if reset {
			name = "reset"
		}
		t.Run(name, func(t *testing.T) {
			h, s := roundFixture(t, Config{Idle: 5 * time.Second}, Invocation{}, answer)
			entered := make(chan struct{})
			done := make(chan struct{})
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				defer close(done)
				defer func() {
					if p := recover(); p != nil && p != http.ErrAbortHandler {
						panic(p)
					}
				}()
				h.serveHTTP(w, r, func() { close(entered) })
			}))
			defer server.Close()
			addr, err := net.ResolveTCPAddr("tcp", server.Listener.Addr().String())
			if err != nil {
				t.Fatal(err)
			}
			conn, err := net.DialTCP("tcp", nil, addr)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := conn.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
					t.Error(err)
				}
			}()
			h.mu.Lock()
			h.cfg.Address = conn.RemoteAddr().String()
			h.mu.Unlock()
			if _, err := fmt.Fprintf(conn, "POST %s HTTP/1.1\r\nHost: %s\r\nContent-Length: 100\r\n\r\nsynthetic_late_secret", targetPath(), conn.RemoteAddr()); err != nil {
				t.Fatal(err)
			}
			awaitValue(t, entered)
			closed := make(chan error, 1)
			go func() { closed <- h.Close("one", testSegment) }()
			awaitValue(t, h.segments[testSegment].ctx.Done())
			if reset {
				if err := conn.SetLinger(0); err != nil {
					t.Fatal(err)
				}
			}
			if err := conn.Close(); err != nil {
				t.Fatal(err)
			}
			if err := awaitValue(t, closed); err != nil {
				t.Fatal(err)
			}
			awaitValue(t, done)
			if len(s.ref) != 1 {
				t.Fatalf("ref=%+v", s.ref)
			}
			f := s.ref[0]
			if f.Rule != "QL34" || !f.Incomplete || f.Truncated != reset || string(f.Request.Body) != "synthetic_late_secret" {
				t.Errorf("ref=%+v", f)
			}
			assertRefusalScan(t, f, true, reset)
		})
	}
}

func TestSubjectToolCloseRefusalOrder(t *testing.T) {
	h, s := fixture(t, answer)
	h.segments[testSegment].inv.Tool = true
	release := make(chan struct{})
	defer func() {
		select {
		case <-release:
		default:
			close(release)
		}
	}()
	w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
	b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.ErrUnexpectedEOF}
	r := httptest.NewRequest("POST", targetPath()+"?tool", nil)
	r.Host, r.Body = "127.0.0.1:1234", b
	first := runSubject(h, w, r, nil)
	awaitValue(t, b.entered)
	closed := make(chan error, 1)
	go func() { closed <- h.Close("one", testSegment) }()
	deadline := time.Now().Add(2 * time.Second)
	for {
		h.mu.Lock()
		active := h.segments[testSegment].active
		h.mu.Unlock()
		if !active {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("tool window did not close")
		}
		time.Sleep(time.Millisecond)
	}
	if err := h.Open(Invocation{ID: "two", Segment: "fedcba9876543210"}); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("POST", "/"+testPrefix+"/fedcba9876543210/?other", nil)
	r.Host = "wrong.invalid"
	second := runSubject(h, httptest.NewRecorder(), r, nil)
	select {
	case <-second:
	case <-time.After(2 * time.Second):
		close(release)
		awaitValue(t, first)
		awaitValue(t, second)
		t.Fatal("other segment refusal waited for the tool read after Close")
	}
	if len(s.ref) != 1 || !strings.HasSuffix(s.ref[0].Request.Target, "?other") {
		t.Fatalf("ref=%+v", s.ref)
	}
	close(release)
	awaitValue(t, first)
	if err := awaitValue(t, closed); err != nil {
		t.Fatal(err)
	}
	if len(s.ref) != 2 || !strings.HasSuffix(s.ref[1].Request.Target, "?tool") || s.ref[1].Rule != "QL34" {
		t.Fatalf("ref=%+v", s.ref)
	}
}
