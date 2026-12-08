package relay

import (
	"context"
	"net/http"
	"testing"
)

func TestU19RefusalOwnTime(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(answer), s, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath()+"/%2e%2e")
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if len(s.ref) != 1 || s.ref[0].Rule != "QL29" || len(s.ex) != 0 || s.ownOpen <= 0 || s.ownClose <= s.ownOpen {
		t.Fatalf("refusals %+v exchanges %+v own %v %v", s.ref, s.ex, s.ownOpen, s.ownClose)
	}
}

func TestU19UnmatchedRelayTime(t *testing.T) {
	s := &timingSink{}
	h, err := NewHandler(Config{Mode: "replay", Origin: "https://upstream.invalid", Prefix: testPrefix, Address: "127.0.0.1:1234"}, roundTrip(func(*http.Request) (*http.Response, error) {
		t.Fatal("replay contacted upstream")
		return nil, nil
	}), s, playbackFunc(func(context.Context, string, Request, []State) (*Response, error) { return nil, nil }))
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Open(Invocation{ID: "one", Segment: testSegment}); err != nil {
		t.Fatal(err)
	}
	request(h, targetPath())
	if err := h.Stop(); err != nil {
		t.Fatal(err)
	}
	if len(s.ex) != 1 || s.ex[0].Class != "unmatched" || s.upClose <= s.upOpen || h.calls != 0 {
		t.Fatalf("exchanges %+v interval %v %v calls %d", s.ex, s.upOpen, s.upClose, h.calls)
	}
}
