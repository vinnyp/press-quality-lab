package main

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestReplayMatchIdentityReachesExchange(t *testing.T) {
	c := pipeConfig("https://example.invalid")
	c.Mode = "replay"
	p := startPipe(t, c)
	p.next(t)
	p.open(t, &relaywire.Open{Invocation: "enum", Segment: "0123456789abcdef", Engine: true})
	p.send(t, &relaywire.EngineRequest{ID: "request", Request: json.RawMessage(`{"segment":"0123456789abcdef","request":{"method":"GET","target":"items"}}`)})
	var match *relaywire.Match
	for match == nil {
		if m, ok := p.next(t).(*relaywire.Match); ok {
			match = m
		}
	}
	p.send(t, &relaywire.Playback{ID: match.ID, Response: json.RawMessage(`{"status":200,"class":"answered","headers":{},"body":"b2s="}`)})
	for {
		if exchange, ok := p.next(t).(*relaywire.Exchange); ok {
			var attr struct {
				ReplayMatch string `json:"replay_match"`
			}
			if err := json.Unmarshal(exchange.Attribution, &attr); err != nil {
				t.Fatal(err)
			}
			if attr.ReplayMatch != match.ID {
				t.Fatalf("exchange match=%q want=%q", attr.ReplayMatch, match.ID)
			}
			break
		}
	}
}
