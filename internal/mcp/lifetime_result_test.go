package mcp

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relay"
)

type lifetimeTransport func(*http.Request) (*http.Response, error)

func (f lifetimeTransport) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type credentialSink struct{ masker *livemask.Masker }

func (s credentialSink) Exchange(e relay.Exchange) error {
	if e.Response != nil {
		for name, values := range e.Response.Headers {
			for _, value := range values {
				s.masker.LearnHeader(livemask.Header{Name: name, Value: value}, livemask.HeaderPolicy{Response: true, ResponseCredentials: []string{"X-Issued"}})
			}
		}
	}
	return nil
}
func (credentialSink) Refusal(relay.Refusal) error                          { return nil }
func (credentialSink) Interval(string, int64, bool, time.Duration) error    { return nil }
func (credentialSink) OwnInterval(string, int64, bool, time.Duration) error { return nil }
func (credentialSink) Fault(string, string) error                           { return nil }

type lifetimeWindow struct {
	handler *relay.Handler
	closing chan struct{}
	done    chan error
}

func (w *lifetimeWindow) Open() error {
	return w.handler.Open(relay.Invocation{ID: "call", Segment: "0123456789abcdef", Server: "subject", SteeringTool: true, CallLimit: 1})
}
func (w *lifetimeWindow) Close() error { return w.handler.Close("call", "0123456789abcdef") }
func (w *lifetimeWindow) CloseContext(ctx context.Context) error {
	go func() { close(w.closing); w.done <- w.Close() }()
	select {
	case err := <-w.done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	}
}

func TestLifetimeResponseCredentialBarrier(t *testing.T) {
	for _, scenario := range []string{"masked_result", "past_bound"} {
		t.Run(scenario, func(t *testing.T) {
			m := livemask.New(nil, nil)
			arrived, release := make(chan struct{}), make(chan struct{})
			transport := lifetimeTransport(func(r *http.Request) (*http.Response, error) {
				close(arrived)
				select {
				case <-release:
					return &http.Response{StatusCode: 200, Header: http.Header{"X-Issued": []string{"synthetic-issued-session"}}, Body: io.NopCloser(strings.NewReader("ordinary response"))}, nil
				case <-r.Context().Done():
					return nil, r.Context().Err()
				}
			})
			h, err := relay.NewHandler(relay.Config{Origin: "https://upstream.invalid", Prefix: "0123456789abcdef0123456789abcdef", Address: "127.0.0.1:1234"}, transport, credentialSink{m}, nil)
			if err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := h.Stop(); err != nil {
					t.Error(err)
				}
			}()
			if err := h.Open(relay.Invocation{ID: "lifetime", Segment: "0123456789abcdef", Server: "subject", Lifetime: true, CallLimit: 1}); err != nil {
				t.Fatal(err)
			}
			requestDone := make(chan struct{})
			go func() {
				defer close(requestDone)
				r := httptest.NewRequest("GET", "/0123456789abcdef0123456789abcdef/0123456789abcdef/items", nil)
				r.Host = "127.0.0.1:1234"
				h.ServeHTTP(httptest.NewRecorder(), r)
			}()
			<-arrived
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"synthetic-issued-session"}]}}`}})
			w := &lifetimeWindow{handler: h, closing: make(chan struct{}), done: make(chan error, 1)}
			released := make(chan struct{})
			if scenario == "masked_result" {
				go func() { <-w.closing; time.Sleep(50 * time.Millisecond); close(release); close(released) }()
			}
			bound := time.Second
			if scenario == "past_bound" {
				bound = 50 * time.Millisecond
			}
			a, err := c.Call("echo_result", json.RawMessage(`{}`), func(elapsed time.Duration) (Timing, error) {
				return Timing{Deadline: bound, Elapsed: elapsed, OverBudget: elapsed >= bound}, nil
			}, w)
			masked := m.Live(string(a.Result))
			if scenario == "past_bound" {
				close(release)
				if closeErr := <-w.done; closeErr != nil {
					t.Error(closeErr)
				}
			} else {
				<-released
			}
			<-requestDone
			if err != nil {
				t.Fatal(err)
			}
			if scenario == "past_bound" {
				if !a.Timeout || len(a.Result) != 0 || a.Kind != "" {
					t.Fatalf("past-bound call exposed result: timeout=%v kind=%q result=%s", a.Timeout, a.Kind, a.Result)
				}
			} else {
				if a.Timeout || a.Kind != "result" {
					t.Fatalf("result not evaluated: %+v", a)
				}
				if masked != `{"content":[{"type":"text","text":"************************"}]}` {
					t.Fatalf("lifetime credential reached agent-facing result: %s", masked)
				}
			}
		})
	}
}
