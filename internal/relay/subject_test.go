package relay

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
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
	entered chan struct{}
	after   <-chan struct{}
	end     error
}

func (b *closingSubjectBody) Read(p []byte) (int, error) {
	close(b.entered)
	<-b.after
	return copy(p, "finished"), b.end
}
func (*closingSubjectBody) Close() error { return nil }

func TestSubjectEOFAtClose(t *testing.T) {
	for _, name := range []string{"during_read", "before_read", "short_body", "abandoned"} {
		t.Run(name, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return answer(r) })
			body := &closingSubjectBody{entered: make(chan struct{}), after: h.segments[testSegment].ctx.Done(), end: io.EOF}
			r := httptest.NewRequest("POST", targetPath(), nil)
			r.Host = "127.0.0.1:1234"
			r.Body = body
			w := &eofSubjectWriter{ResponseRecorder: httptest.NewRecorder(), interrupted: make(chan struct{})}
			body.after = w.interrupted
			cancel := func() {}
			if name == "short_body" {
				body.end = io.ErrUnexpectedEOF
			}
			if name == "abandoned" || name == "before_read" {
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
					if name == "before_read" {
						h.segments[testSegment].cancel()
						cancel()
					}
				})
			}()
			if name != "before_read" {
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
}

func (w *eofSubjectWriter) SetReadDeadline(time.Time) error { return nil }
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

func TestSubjectDrainAfterClose(t *testing.T) {
	for _, name := range []string{"cli_short", "server_eof", "idle", "whole", "grade", "size"} {
		t.Run(name, func(t *testing.T) {
			cfg := Config{}
			inv := Invocation{}
			if name == "server_eof" {
				inv.Server = "synthetic_server"

			}
			if name == "idle" {
				cfg.Idle = 20 * time.Millisecond
			}
			if name == "whole" {
				cfg.Whole = 20 * time.Millisecond
			}
			if name == "size" {
				cfg.BodyLimit = 10
			}
			h, s := roundFixture(t, cfg, inv, func(*http.Request) (*http.Response, error) {
				t.Error("unfinished request forwarded")
				return nil, io.ErrUnexpectedEOF
			})
			w := &subjectDeadlineWriter{ResponseRecorder: httptest.NewRecorder(), expired: make(chan struct{})}
			release := make(chan struct{})
			b := &lateSubjectBody{entered: make(chan struct{}), after: release, expired: w.expired, end: io.ErrUnexpectedEOF}
			if name == "server_eof" {
				b.end = io.EOF
			}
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
			go func() { closed <- h.Close("one", testSegment) }()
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
			truncated := name == "idle" || name == "whole" || name == "grade" || name == "size"
			if len(s.ex) != 0 || len(s.ref) != 1 {
				t.Fatalf("ex=%+v ref=%+v", s.ex, s.ref)
			}
			f := s.ref[0]
			want := "early_synthetic_late_secret"
			if name == "idle" || name == "whole" || name == "grade" {
				want = "early_"
			}
			if name == "size" {
				want = "early_synt"
			}
			if !f.Incomplete || f.Rule != "QL34" || f.Status != 0 || f.Invocation != "one" || f.Truncated != truncated || string(f.Request.Body) != want {
				t.Fatalf("ref=%+v body=%q", f, f.Request.Body)
			}
			assertRefusalScan(t, f, !truncated, truncated)
		})
	}
}
