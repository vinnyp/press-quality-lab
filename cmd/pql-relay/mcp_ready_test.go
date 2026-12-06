package main

import (
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"testing"
)

func TestMCPOpenAcknowledgement(t *testing.T) {
	p := startPipe(t, pipeConfig("https://api.example"))
	if _, ok := p.next(t).(*relaywire.Ready); !ok {
		t.Fatal("relay not ready")
	}
	p.send(t, &relaywire.Open{Invocation: "start", Segment: "0123456789abcdef", Server: "server", Acknowledge: "opening"})
	result, ok := p.next(t).(*relaywire.EngineResult)
	if !ok || result.ID != "opening" || !result.Handled {
		t.Fatalf("opening reply %+v", result)
	}
	p.send(t, &relaywire.Close{Invocation: "start", Segment: "0123456789abcdef"})
	if _, ok := p.next(t).(*relaywire.Closed); !ok {
		t.Fatal("start not closed")
	}
	p.send(t, &relaywire.Open{Invocation: "call", Segment: "0123456789abcdef", Server: "server", Tool: true, Acknowledge: "calling"})
	result, ok = p.next(t).(*relaywire.EngineResult)
	if !ok || result.ID != "calling" || !result.Handled {
		t.Fatalf("call reply %+v", result)
	}
}
