package relay

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRecordingSchemaRequestRefusals(t *testing.T) {
	for _, row := range []struct {
		name, method string
		headers      http.Header
		status       int
	}{
		{"control", "GET", http.Header{"X-Kept": {"x"}}, 200},
		{"method_lower", "get", http.Header{"X-Kept": {"x"}}, 501},
		{"method_long", strings.Repeat("A", 17), http.Header{"X-Kept": {"x"}}, 501},
		{"header_name", "GET", http.Header{strings.Repeat("X", 257): {"x"}}, 431},
		{"header_count", "GET", http.Header{"X-Kept": make([]string, 257)}, 431},
	} {
		t.Run(row.name, func(t *testing.T) {
			calls := 0
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) { calls++; return okResponse(r), nil })
			r := httptest.NewRequest(row.method, "/"+testPrefix+"/"+testSegment+"/items", nil)
			r.Host = h.cfg.Address
			r.Header = row.headers
			w := httptest.NewRecorder()
			h.ServeHTTP(w, r)
			if w.Code != row.status {
				t.Fatalf("status %d", w.Code)
			}
			if row.status == 200 {
				if calls != 1 || len(s.ex) != 1 || len(s.ref) != 0 {
					t.Fatalf("control: calls %d exchanges %d refusals %d", calls, len(s.ex), len(s.ref))
				}
			} else {
				if calls != 0 || len(s.ex) != 0 || len(s.ref) != 1 {
					t.Fatalf("refusal: calls %d exchanges %d refusals %d", calls, len(s.ex), len(s.ref))
				}
				if s.ref[0].Rule != "QL29" || s.ref[0].Status != row.status || s.ref[0].Invocation != "one" {
					t.Fatalf("%+v", s.ref[0])
				}
			}
		})
	}
}
func TestRecordingSchemaResponseCut(t *testing.T) {
	for _, kind := range []string{"control", "count", "name"} {
		t.Run(kind, func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				a := okResponse(r)
				a.Header = make(http.Header)
				count := 256
				if kind == "count" {
					count = 257
				}
				for i := 0; i < count; i++ {
					a.Header[fmt.Sprintf("X-%03d", i)] = []string{"v"}
				}
				if kind == "name" {
					a.Header[strings.Repeat("X", 257)] = []string{"v"}
				}
				return a, nil
			})
			w := request(h, "/"+testPrefix+"/"+testSegment+"/items")
			if w.Code != 200 || len(s.ex) != 1 {
				t.Fatalf("%d %+v", w.Code, s.ex)
			}
			e := s.ex[0]
			if kind == "control" {
				if e.Closed != "completed" || len(e.Response.Body) == 0 {
					t.Fatal(e)
				}
			} else {
				if e.Class != "answered" || e.Closed != "bound" || e.Cause != "exchange_bound" || len(e.Response.Body) != 0 || e.Response.Status != 200 || len(e.Response.Headers) != 256 {
					t.Fatal(e)
				}
			}
		})
	}
}
func TestRecordingSchemaRawHeaderCount(t *testing.T) {
	for _, n := range []int{256, 257} {
		raw := "GET / HTTP/1.1\r\n" + strings.Repeat("X: v\r\n", n) + "\r\n"
		if got := recordingHeadersFit(nil, []byte(raw)); got != (n == 256) {
			t.Fatal(n, got)
		}
	}
}

// QL32's header-section bound precedes a response's schema reduction.
func TestRecordingResponseSectionBound(t *testing.T) {
	for _, size := range []int{1024, 65537} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			h, s := fixture(t, func(r *http.Request) (*http.Response, error) {
				response := okResponse(r)
				response.Header = http.Header{"X-Large": {strings.Repeat("v", size)}}
				return response, nil
			})
			_, aborted := serve(t, h, httptest.NewRequest("GET", "/"+testPrefix+"/"+testSegment+"/items", nil))
			if len(s.ex) != 1 {
				t.Fatalf("exchanges %d", len(s.ex))
			}
			e := s.ex[0]
			if size == 1024 {
				if aborted || e.Response == nil || e.Closed != "completed" {
					t.Fatal(e)
				}
			} else if !aborted || e.Response != nil || e.Class != "remote-failed" || e.Closed != "bound" || e.Cause != "exchange_bound" {
				t.Fatal(e)
			}
		})
	}
}
