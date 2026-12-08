package relay

import (
	"context"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"
	"time"
)

func TestReplayDerivedPrecedence(t *testing.T) {
	for _, status := range []int{401, 403} {
		if got := Classify(ClassInput{Status: status, Canary: true, Derived: true}); got != "remote-refused" {
			t.Fatalf("status %d class %s", status, got)
		}
	}
}

type orderedOpenSink struct {
	observations
	positions []int64
}

func (s *orderedOpenSink) Interval(_ string, n int64, open bool, _ time.Duration) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if open {
		s.positions = append(s.positions, n)
	}
	return nil
}
func TestReplayConcurrentOpenOrder(t *testing.T) {
	sink := &orderedOpenSink{}
	h, err := NewHandler(Config{Mode: "replay", Origin: "https://upstream.invalid", BasePath: "/v1", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(func(*http.Request) (*http.Response, error) { t.Fatal("upstream"); return nil, nil }), sink, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) { return nil, nil }))
	if err != nil {
		t.Fatal(err)
	}
	if err = h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	first, release, done := make(chan struct{}), make(chan struct{}), make(chan struct{})
	go func() {
		defer close(done)
		h.serveHTTP(httptest.NewRecorder(), orderedRequest(), func() { close(first); <-release })
	}()
	<-first
	h.ServeHTTP(httptest.NewRecorder(), orderedRequest())
	close(release)
	<-done
	if err = h.Stop(); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(sink.positions, []int64{1, 2}) {
		t.Fatalf("open order %v", sink.positions)
	}
}

func orderedRequest() *http.Request {
	r := httptest.NewRequest("GET", targetPath()+"/items", nil)
	r.Host = "127.0.0.1:1234"
	return r
}
