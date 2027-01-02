package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
	"time"
)

// QL66: hint comparisons apply to declared tools independently of whether they run.
func TestMCPHints(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, kind := range []string{"reader", "local_writer", "writer", "destructive"} {
			for _, hint := range []any{true, false, "missing", "malformed"} {
				name := kind + "_" + string(mode) + "_" + hintName(hint)
				t.Run(name, func(t *testing.T) {
					effect := "none"
					var destructive any
					if kind == "writer" || kind == "destructive" {
						effect = "writes"
					}
					if kind == "destructive" {
						destructive = true
					}
					ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"expected": nil, "earlier": plan.Array{}, "family": "mcp", "probe": "hints", "parameters": plan.Object{"tools": plan.Array{plan.Object{"name": "tool", "remote_effect": effect, "destructive": destructive}}}}}
					ch.Subject = plan.Object{"live": plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "tool", "remote_effect": effect, "destructive": destructive, "local_writes": kind == "local_writer"}}}}}
					m := &observe.MCPFacts{Kind: "result", Names: []string{"tool"}}
					// Supply wire annotations through the same reading path as the live source.
					m.KeepToolHints("tool", plan.Object{"annotations": plan.Object{"readOnlyHint": hint, "destructiveHint": hint}})
					run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: m}}
					e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}}
					got := Resolve(ch, observe.Controls{}, e)
					want := Outcome("held")
					if effect == "writes" && hint == true || destructive == true && hint == false {
						want = "not_held"
					}
					if got.Fault != nil || got.Outcome != want || got.Cause != "" {
						t.Fatalf("QL66 outcome=%q want %q: %+v", got.Outcome, want, got)
					}
					m.Names = nil
					m.Hints = nil
					if r := Resolve(ch, observe.Controls{}, e); r.Outcome != "held" {
						t.Fatalf("unlisted: %+v", r)
					}
					m.Faulted = true
					if r := Resolve(ch, observe.Controls{}, e); r.Outcome != NotObserved || r.Cause != "listing_incomplete" {
						t.Fatalf("incomplete: %+v", r)
					}
				})
			}
		}
	}
}
func hintName(v any) string {
	if v == true {
		return "true"
	}
	if v == false {
		return "false"
	}
	if s, ok := v.(string); ok {
		return s
	}
	return "invalid"
}

// QL42, QL68: gap outcomes precede collection faults and final overrides.
func TestExclusionGapPrecedesOverrides(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		ch := plan.Check{Mode: mode, Subject: plan.Object{"binary": plan.Object{"placeholder": "missing"}}, Preimage: plan.Object{"family": "exclusion", "probe": "gap"}}
		r := Resolve(ch, observe.Controls{}, Evidence{RecordingBound: true})
		r = FinalOverride(ch, r)
		if r.Outcome != NotObserved || r.Reason != "input_missing" || r.Cause != "no_credit_left" {
			t.Fatal(r)
		}
	}
}

// QL42, QL66: listing failures precede contradictions and duplicate entries can contradict.
func TestMCPHintPrecedenceAndDuplicates(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "hints", "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{"tools": plan.Array{plan.Object{"name": "writer", "remote_effect": "writes"}}}}}
	for _, row := range []struct {
		name    string
		mutate  func(*observe.Run)
		outcome Outcome
		cause   string
	}{
		{"duplicate_contradiction", func(r *observe.Run) {
			r.Live.MCP.Hints = []observe.ToolHints{{Name: "writer", ReadOnly: false, Destructive: "missing"}, {Name: "writer", ReadOnly: true, Destructive: "malformed"}}
		}, "not_held", ""},
		{"cut_before_contradiction", func(r *observe.Run) { r.Live.MCP.Cut = true }, NotObserved, "listing_incomplete"},
		{"crash", func(r *observe.Run) { r.Live.MCP.Crashed = true }, NotObserved, "listing_incomplete"},
		{"handshake", func(r *observe.Run) { r.Live.MCP.Start = &observe.MCPFacts{Kind: "rpc_error"} }, NotObserved, "listing_incomplete"},
		{"ended", func(r *observe.Run) { r.Live.MCP.ServerEnded = true }, NotObserved, "listing_incomplete"},
		{"error_result", func(r *observe.Run) { r.Live.MCP.Kind = "error_result" }, NotObserved, "listing_incomplete"},
		{"budget", func(r *observe.Run) {
			r.Live.Timing.OverBudget = true
			r.Live.Timing.KnownFastWithin = true
			r.Live.Timing.Elapsed = time.Second
			r.Live.Timing.Deadline = time.Second
		}, NotObserved, "listing_incomplete"},
		{"covered", func(r *observe.Run) {
			r.Live.Exchanges = []observe.Exchange{{Position: 1, Class: "remote-failed", Status: 503}}
		}, NotObserved, "remote_failed"},
		{"unrelated_malformed", func(r *observe.Run) { r.Live.MCP.Hints[0].Destructive = "malformed" }, "not_held", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result", Hints: []observe.ToolHints{{Name: "writer", ReadOnly: true, Destructive: "missing"}}}}}
			row.mutate(&run)
			got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}})
			if got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}
