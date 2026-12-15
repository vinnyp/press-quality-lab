package main

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestSteeringRelayCallbacks(t *testing.T) {
	// A valid refusal context reaches the client before its transport is ready.
	// This distinguishes forwarding the trial context from silently dropping it.
	source := &liveCommandSource{relay: &unconfined.RelayClient{}, config: relaywire.Config{Prefix: "0123456789abcdef0123456789abcdef"}}
	callbacks := source.steeringRelayCallbacks(unconfined.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","runbook":null,"family":"mcp","occurrence":1}`)})
	if got := callbacks.BaseURL("0123456789abcdef"); got != "http://127.0.0.1:0/0123456789abcdef0123456789abcdef/0123456789abcdef" {
		t.Fatalf("segment URL %q", got)
	}
	err := callbacks.OpenReady(relaywire.Open{Invocation: "trial", Segment: "0123456789abcdef", Lifetime: true, Server: "trial", CallLimit: 1})
	if err == nil || err.Error() != "empty refusal target prefix" {
		t.Fatalf("open context: %v", err)
	}
	if len(source.mcpReady) != 0 {
		t.Fatal("failed Open retained its acknowledgement wait")
	}
}
