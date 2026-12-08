package relay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestErrorPathAnswers(t *testing.T) {
	for _, arm := range []string{"key_unset", "injected_429", "injected_5xx", "canary_bad_key"} {
		t.Run(arm, func(t *testing.T) {
			h, _ := roundFixture(t, Config{Credentials: []Credential{{Env: "SUPPLIED", Location: "header", Name: "X-Supplied", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Stimulus: arm}, func(*http.Request) (*http.Response, error) {
				return &http.Response{StatusCode: 200, Header: http.Header{}, Body: http.NoBody}, nil
			})
			count := 1
			if arm == "canary_bad_key" {
				count = 2
			}
			for i := 0; i < count; i++ {
				r := httptest.NewRequest("GET", targetPath(), nil)
				r.Header.Set("X-Supplied", "pql-synthetic-bad")
				w, _ := serve(t, h, r)
				if arm == "canary_bad_key" && i == 0 {
					continue
				}
				status := 401
				if arm == "injected_429" {
					status = 429
				}
				if arm == "injected_5xx" {
					status = 503
				}
				if w.Code != status || w.Header().Get("Content-Type") != "text/plain" || !strings.HasPrefix(w.Body.String(), "pql:") {
					t.Fatalf("status=%d headers=%v body=%q", w.Code, w.Header(), w.Body.String())
				}
				if (status == 429 || status == 503) && w.Header().Get("Retry-After") != "1" {
					t.Fatal("missing retry delay")
				}
			}
		})
	}
}

func TestErrorPathReplayInjected(t *testing.T) {
	observations := &observations{}
	h, err := NewHandler(Config{Mode: "replay", Origin: "https://upstream.invalid", BasePath: "/api", Prefix: testPrefix, Address: "127.0.0.1:1234", Credentials: []Credential{{Env: "SUPPLIED", Location: "header", Name: "X-Supplied", Values: []string{"supplied"}}}}, roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("replay forwarded"); return nil, nil }), observations, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) {
		return &Response{Class: "injected", Status: 401, Headers: http.Header{"Content-Type": {"text/plain"}}, Body: []byte("pql: injected error")}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := h.Stop(); err != nil {
			t.Error(err)
		}
	}()
	if err = h.Open(Invocation{ID: "one", Segment: testSegment, Stimulus: "key_unset"}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-Supplied", "")
	w, _ := serve(t, h, r)
	if w.Code != 401 || len(observations.ex) != 1 || observations.ex[0].Class != "injected" {
		t.Fatalf("code %d exchanges %+v", w.Code, observations.ex)
	}
}

func TestErrorPathCanaryOutsideLocation(t *testing.T) {
	h, observed := roundFixture(t, Config{Credentials: []Credential{{Env: "SUPPLIED", Location: "header", Name: "X-Supplied", Secret: true, BadValues: []string{"pql-synthetic-bad"}}}}, Invocation{Stimulus: "canary_bad_key"}, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 401, Header: http.Header{}, Body: http.NoBody}, nil
	})
	r := httptest.NewRequest("GET", targetPath()+"?extra=pql-synthetic-bad", nil)
	w, _ := serve(t, h, r)
	if w.Code != 401 || len(observed.ex) != 1 || !observed.ex[0].Canary || observed.ex[0].Credentials[0].State != "absent" {
		t.Fatal("canary outside location was not reported")
	}
}

func TestReplayInjectedForeign(t *testing.T) {
	observed := &observations{}
	h, err := NewHandler(Config{Mode: "replay", Origin: "https://upstream.invalid", BasePath: "/api", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("replay forwarded"); return nil, nil }), observed, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) {
		return &Response{Class: "injected", Status: 401, Headers: http.Header{}, Body: []byte("pql: injected error")}, nil
	}))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := h.Stop(); e != nil {
			t.Error(e)
		}
	}()
	if err = h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest("GET", targetPath(), nil)
	w, _ := serve(t, h, r)
	if w.Code != 401 || len(observed.ex) != 1 || observed.ex[0].Class != "injected" {
		t.Fatalf("control code %d exchanges %+v", w.Code, observed.ex)
	}
	r.Header.Set("Authorization", "Bearer foreign")
	w, _ = serve(t, h, r)
	if w.Code != 401 || len(observed.ex) != 2 || observed.ex[1].Class != "injected" || observed.ex[1].Cause != "" || w.Body.String() != "pql: injected error" {
		t.Fatalf("code %d exchanges %+v", w.Code, observed.ex)
	}
}
func TestDeclaredEmptyHeader(t *testing.T) {
	h, _ := roundFixture(t, Config{Credentials: []Credential{{Env: "SUPPLIED", Location: "header", Name: "X-Supplied", Values: []string{"supplied"}}}}, Invocation{}, nil)
	r := httptest.NewRequest("GET", targetPath(), nil)
	r.Header.Set("X-Supplied", "supplied")
	states, facts := h.credentials(r, nil, Invocation{})
	if facts.Foreign || len(states) != 1 || states[0].State != "supplied" {
		t.Fatalf("control states %+v facts %+v", states, facts)
	}
	r.Header.Set("X-Supplied", "")
	states, facts = h.credentials(r, nil, Invocation{})
	if facts.Foreign || len(states) != 1 || states[0].State != "absent" {
		t.Fatalf("states %+v facts %+v", states, facts)
	}
}

func TestRelaunchExchangeOrdinals(t *testing.T) {
	h, observed := roundFixture(t, Config{}, Invocation{}, func(*http.Request) (*http.Response, error) {
		return &http.Response{StatusCode: 200, Header: http.Header{}, Body: http.NoBody}, nil
	})
	r := httptest.NewRequest("GET", targetPath(), nil)
	w, _ := serve(t, h, r)
	if w.Code != 200 {
		t.Fatal(w.Code)
	}
	if err := h.Close("one", testSegment); err != nil {
		t.Fatal(err)
	}
	second := strings.Repeat("b", 16)
	if err := h.Open(Invocation{ID: "one", Segment: second}); err != nil {
		t.Fatal(err)
	}
	r = httptest.NewRequest("GET", "/"+testPrefix+"/"+second, nil)
	w, _ = serve(t, h, r)
	if w.Code != 200 || len(observed.ex) != 2 || observed.ex[0].Ordinal != 1 || observed.ex[1].Ordinal != 2 {
		t.Fatalf("code %d exchanges %+v", w.Code, observed.ex)
	}
}
