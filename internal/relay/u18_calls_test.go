package relay

import (
	"context"
	"errors"
	"net/http"
	"testing"
)

type callWitness struct {
	observations
	calls []string
}

func (s *callWitness) Call(id string) error { s.calls = append(s.calls, id); return nil }

func TestU18AttemptCount(t *testing.T) {
	for _, identity := range []bool{false, true} {
		name := "Subject"
		if identity {
			name = "Identity"
		}
		t.Run(name, func(t *testing.T) {
			sink := &callWitness{}
			origin := "https://upstream.invalid"
			if identity {
				origin = "http://127.0.0.1:1"
			}
			h, err := NewHandler(Config{Origin: origin, Address: "127.0.0.1:1234", Prefix: testPrefix}, roundTrip(func(*http.Request) (*http.Response, error) {
				if len(sink.calls) != 1 {
					t.Errorf("inflight attempt absent: %v", sink.calls)
				}
				return nil, errors.New("synthetic dial failure")
			}), sink, nil)
			if err != nil {
				t.Fatal(err)
			}
			if identity {
				if err := h.Identity(context.Background(), "identity"); err == nil {
					t.Fatal("dial failure lost")
				}
			} else {
				if err := h.Open(Invocation{ID: "invocation", Segment: testSegment}); err != nil {
					t.Fatal(err)
				}
				request(h, "/"+testPrefix+"/"+testSegment+"/items")
			}
			want := "invocation"
			if identity {
				want = "identity"
			}
			if len(sink.calls) != 1 || sink.calls[0] != want {
				t.Fatalf("attempt attribution %v; want %s", sink.calls, want)
			}
		})
	}
}
