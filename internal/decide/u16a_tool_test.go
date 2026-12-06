package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestU16aServerStartIgnoresToolPredicate(t *testing.T) {
	for _, row := range []struct {
		name, predicate string
		expected        plan.Object
	}{
		{"Request", "request_equals", plan.Object{"literal": plan.Object{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}},
		{"ComputedExit", "exit_code", plan.Object{"computation": plan.Object{"argv": plan.Array{"/usr/bin/printf", "0"}}, "reads": plan.Array{}}},
		{"Compares", "stdout_equals", plan.Object{"literal": "value"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"mcp": plan.Object{"calls_per_start": plan.Object{"min": strictjson.Number("1"), "max": strictjson.Number("3")}, "tools": plan.Array{plan.Object{"name": "read"}}}}}, Preimage: plan.Object{"family": nil, "probe": nil, "earlier": plan.Array{}, "runbook": "book", "step": "tool", "predicate": row.predicate, "expected": row.expected, "invocation": plan.Object{"tool": "read"}, "parameters": plan.Object{"exit_codes": nil}}}
			if row.name == "Compares" {
				object(ch.Preimage["parameters"])["compares"] = plan.Object{"steps": plan.Array{"before", "tool"}}
			}
			start := observe.Invocation{Key: observe.Key{"kind": "server_start", "runbook": "book"}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result"}}}}
			if got := liveLevel7(ch, observe.Controls{}, Evidence{Invocations: []observe.Invocation{start}}); row.name != "Compares" && (got.Cause != "bypass" || got.Reason != "network_unverifiable") {
				t.Fatalf("start shortfall: %+v", got)
			}
			if !RunbookServerMayCall(ch, observe.Controls{}, Evidence{Invocations: []observe.Invocation{start}}) {
				t.Fatalf("successful server start prevented the tool call: before %+v after %+v", BeforeComputations(ch, observe.Controls{}, Evidence{Invocations: []observe.Invocation{start}}), liveLevel7(ch, observe.Controls{}, Evidence{Invocations: []observe.Invocation{start}}))
			}
		})
	}
}

func TestU16aToolOutcomes(t *testing.T) {
	for _, row := range []struct {
		name          string
		facts         observe.MCPFacts
		codes         plan.Array
		outcome       Outcome
		reason, cause string
		step          int
	}{
		{"Success", observe.MCPFacts{Kind: "result"}, nil, "", "", "", 0},
		{"DefaultRejectsError", observe.MCPFacts{Kind: "error_result"}, nil, "not_held", "", "", 24},
		{"AcceptsError", observe.MCPFacts{Kind: "rpc_error"}, plan.Array{strictjson.Number("1")}, "", "", "", 0},
		{"RejectsSuccess", observe.MCPFacts{Kind: "result"}, plan.Array{strictjson.Number("1")}, "not_held", "", "", 24},
		{"CutBeforeExit", observe.MCPFacts{Kind: "rpc_error", Cut: true}, nil, NotObserved, "harness_fault", "result_cut", 21},
		{"InputBeforeCut", observe.MCPFacts{Kind: "rpc_error", Cut: true, InputRequired: true}, nil, NotObserved, "precondition_unmet", "mcp_input_required", 21},
	} {
		t.Run(row.name, func(t *testing.T) {
			var codes any
			if row.codes != nil {
				codes = row.codes
			}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "exit_codes": plan.Array{strictjson.Number("1")}}}}, Preimage: plan.Object{"family": nil, "invocation": plan.Object{"tool": "read"}, "parameters": plan.Object{"exit_codes": codes}}}
			run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &row.facts}}
			got, step := liveInvocationDecision(ch, run, Evidence{})
			if got.Outcome != row.outcome || string(got.Reason) != row.reason || got.Cause != row.cause || step != row.step {
				t.Fatalf("got %+v step %d", got, step)
			}
		})
	}
}

func TestU16aServerDeath(t *testing.T) {
	for _, probe := range []string{"call", "forced_budget"} {
		for _, occurrence := range []string{"2", "3", "4"} {
			t.Run(probe+"_"+occurrence, func(t *testing.T) {
				ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": "mcp", "probe": probe}}
				run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Crashed: true}}}
				key := observe.Key{"kind": "tool_call", "start": plan.Object{"occurrence": strictjson.Number(occurrence)}}
				e := Evidence{Invocations: []observe.Invocation{{Key: key, Run: run}}}
				got := liveLevel7(ch, observe.Controls{}, e)
				if probe == "forced_budget" && occurrence == "3" {
					if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "mcp_server_ended" {
						t.Fatalf("budgeted death %+v", got)
					}
				} else if got.Outcome != "not_held" || got.FailureKind != "crashed" {
					t.Fatalf("first death %+v", got)
				}
				run.Live.MCP = &observe.MCPFacts{ServerEnded: true}
				got, step := liveInvocationDecision(ch, run, Evidence{})
				if got.Outcome != NotObserved || got.Cause != "mcp_server_ended" || step != 16 {
					t.Fatalf("later death %+v step %d", got, step)
				}
			})
		}
	}
}

func TestU16aQL29Refusal(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"family": nil}}
	run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Class: "foreign"}, {Refusal: "QL29"}}}}
	got, step := liveInvocationDecision(ch, run, Evidence{})
	if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "relay_refused_request" || step != 10 {
		t.Fatalf("%+v step %d", got, step)
	}
}
