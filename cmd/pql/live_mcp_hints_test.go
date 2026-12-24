package main

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

func TestMCPListingHintObservation(t *testing.T) {
	r := observe.Run{Live: &observe.LiveFacts{MCP: &observe.MCPFacts{}}}
	tools := []json.RawMessage{json.RawMessage(`{"name":"reader","annotations":{"readOnlyHint":true,"destructiveHint":null}}`), json.RawMessage(`{"name":"writer","annotations":null}`)}
	observeMCPListing(&r, tools, []mcp.Stream{{Bytes: []byte(`{"tools":[],"nextCursor":"page"}`)}})
	facts := r.Live.MCP
	if !facts.ListingObserved || len(facts.Names) != 2 || len(facts.Hints) != 2 || facts.Hints[0].ReadOnly != true || facts.Hints[0].Destructive != "malformed" || facts.Hints[1].ReadOnly != "malformed" || facts.Hints[1].Destructive != "malformed" {
		t.Fatalf("%+v", facts)
	}
}
