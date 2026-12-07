package relay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestReplayMatchedServing(t *testing.T) {
	for _, row := range []struct {
		name, class, closed, stimulus string
		status                        int
		response, foreign, unmatched  bool
	}{
		{"LAE3_unmatched", "unmatched", "completed", "injected_429", 503, false, false, true},
		{"unmatched_before_foreign", "unmatched", "completed", "", 503, false, true, true},
		{"LAE11_canary_401", "answered", "completed", "canary_bad_key", 401, true, false, false},
		{"LAE11_injected_429", "injected", "completed", "injected_429", 429, true, false, false},
		{"bound_status", "answered", "bound", "", 200, true, false, false},
		{"bound_no_response", "remote-failed", "bound", "", 0, false, false, false},
		{"remote_failure_no_response", "remote-failed", "failed", "", 0, false, false, false},
		{"remote_failure_status", "remote-failed", "completed", "", 503, true, false, false},
		{"injected_foreign", "injected", "completed", "injected_429", 429, true, true, false},
		{"foreign_after_matching", "foreign", "completed", "injected_429", 403, true, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			observations := &observations{}
			matched := 0
			matcher := playbackFunc(func(_ context.Context, id string, request Request, states []State) (*Response, error) {
				matched++
				if id != "one" || len(states) != 1 {
					t.Fatalf("match id=%s states=%v", id, states)
				}
				if row.unmatched {
					return nil, nil
				}
				response := &Response{Class: row.class, Closed: row.closed}
				if row.closed == "bound" {
					response.Cause = "exchange_bound"
				}
				if row.response {
					response.Status = row.status
					if row.foreign && row.class != "injected" {
						response.Status = 200
						response.Class = "answered"
					}
					response.Headers = http.Header{"X-Unused": {"pqlheader"}, "Content-Encoding": {"gzip"}, "Content-Length": {"99"}, "Set-Cookie": {"session=pqlmasked00000003; Path=/"}}
					response.Body = []byte("served")
					if row.closed == "bound" {
						response.Body = nil
					}
				}
				return response, nil
			})

			handler, err := NewHandler(Config{Mode: "replay", Origin: "https://upstream.invalid", BasePath: "/v1", Prefix: testPrefix, Address: "127.0.0.1:1234", Credentials: []Credential{{Env: "SYNTH", Location: "header", Name: "X-Synth", Secret: true, Values: []string{"supplied"}, BadValues: []string{"rejected"}}}}, roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("replay dialed upstream"); return nil, nil }), observations, matcher)
			if err != nil {
				t.Fatal(err)
			}
			if err = handler.Open(Invocation{ID: "one", Segment: testSegment, Given: true, Stimulus: row.stimulus}); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := handler.Stop(); err != nil {
					t.Error(err)
				}
			})
			target := "items"
			if row.unmatched {
				target = "missing"
			}
			req := httptest.NewRequest("GET", targetPath()+"/"+target, nil)
			req.Header.Set("X-Synth", "supplied")
			if row.stimulus == "canary_bad_key" {
				req.Header.Set("X-Synth", "rejected")
			}
			if row.foreign {
				req.Header.Set("X-Synth", "foreign")
			}
			w, aborted := serve(t, handler, req)
			if matched != 1 {
				t.Fatalf("match calls=%d", matched)
			}
			if len(observations.ex) != 1 {
				t.Fatalf("exchanges=%v", observations.ex)
			}
			x := observations.ex[0]
			if x.Class != row.class || x.Closed != row.closed || aborted != (row.status == 0) {
				t.Fatalf("exchange=%+v aborted=%v", x, aborted)
			}
			if row.status != 0 && w.Code != row.status {
				t.Fatalf("status=%d", w.Code)
			}
			if row.unmatched && w.Body.String() != "pql: not recorded" {
				t.Fatalf("refusal=%q", w.Body.String())
			}
			if row.closed == "bound" && (x.Cause != "exchange_bound" || w.Body.Len() != 0) {
				t.Fatalf("bound=%+v body=%s", x, w.Body)
			}
			if row.response && (!row.foreign || row.class == "injected") {
				if w.Header().Get("Content-Encoding") != "" || w.Header().Get("X-Unused") != "pqlheader" || w.Header().Get("Set-Cookie") != "session=pqlmasked00000003; Path=/" {
					t.Fatalf("headers=%v", w.Header())
				}
				want := "6"
				if row.closed == "bound" {
					want = "0"
				}
				if w.Header().Get("Content-Length") != want {
					t.Fatalf("length=%s", w.Header().Get("Content-Length"))
				}
			}
		})
	}
}
