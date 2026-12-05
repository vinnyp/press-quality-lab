package unconfined

import (
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strings"
	"testing"
)

func TestRelayClosedNilGuard(t *testing.T) {
	c := &RelayClient{}
	if err := c.dispatch((*relaywire.Closed)(nil)); err == nil {
		t.Fatal("nil closed accepted")
	}
}
func TestRelayDetachedFaultMasked(t *testing.T) {
	sink := &relayMemory{}
	key := relayWindow{invocation: "one"}
	c := &RelayClient{masker: relayTestMask{}, sink: sink, barriers: map[relayWindow]chan struct{}{key: make(chan struct{})}, barrierDetached: map[relayWindow]bool{key: true}}
	if err := c.dispatch(&relaywire.Closed{Invocation: "one", Error: "dial https://upstream.invalid/items?private=value test-secret"}); err != nil {
		t.Fatal(err)
	}
	if len(sink.raw) != 1 {
		t.Fatalf("frames %d", len(sink.raw))
	}
	f := relayFrameAs[*relaywire.Fault](t, sink.raw[0])
	if strings.Contains(f.Cause, "test-secret") || strings.Contains(f.Cause, "private=value") || !strings.Contains(f.Cause, "***********") {
		t.Fatalf("unsafe synthetic cause %q", f.Cause)
	}
}

func TestRelayQueryDiagnosticQuotes(t *testing.T) {
	if got := stripRelayQueries(`Get "https://upstream.invalid/items?hidden=value": failed`); got != `Get "https://upstream.invalid/items": failed` {
		t.Fatalf("diagnostic %q", got)
	}
}
