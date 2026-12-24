package main

import (
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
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

// QL66: nameless entries affect listing validity, but not named-tool hints.
func TestMCPNamelessListingHints(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, named := range []bool{false, true} {
			t.Run(string(mode)+fmt.Sprint(named), func(t *testing.T) {
				tools := []json.RawMessage{json.RawMessage(`{"name":null}`)}
				names := plan.Array{}
				want := decide.Outcome("held")
				if named {
					tools = append(tools, json.RawMessage(`{"name":"writer","annotations":{"readOnlyHint":true}}`))
					names = append(names, "writer")
					want = "not_held"
				}
				run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result"}}}
				observeMCPListing(&run, tools, []mcp.Stream{{Bytes: []byte(`{"tools":[]}`)}})
				ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "hints", "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{"tools": plan.Array{plan.Object{"name": "writer", "remote_effect": "writes"}}}}}
				evidence := decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Run: run}}}
				got := decide.Resolve(ch, observe.Controls{}, evidence)
				if got.Outcome != want || got.Cause != "" || named && got.FailureKind != "predicate" {
					t.Fatalf("hints: %+v", got)
				}
				ch.Subject = plan.Object{"live": plan.Object{"mcp": plan.Object{"calls_per_start": plan.Object{"min": strictjson.Number("1")}}}}
				ch.Preimage["probe"] = "listing"
				ch.Preimage["parameters"] = plan.Object{"tools": names}
				got = decide.Resolve(ch, observe.Controls{}, evidence)
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatalf("listing: %+v", got)
				}
			})
		}
	}
}
