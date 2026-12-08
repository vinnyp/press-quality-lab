package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestMCPDecisions(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, probe, kind          string
			cut, input, crashed, ended bool
			outcome                    Outcome
			cause, failure             string
		}{
			{name: "CallResult", probe: "call", kind: "result", outcome: "held"},
			{name: "CallError", probe: "call", kind: "error_result", outcome: "not_held", failure: "predicate"},
			{name: "InvalidError", probe: "invalid", kind: "rpc_error", outcome: "held"},
			{name: "InvalidSuccess", probe: "invalid", kind: "result", outcome: "not_held", failure: "predicate"},
			{name: "BoundErrorContent", probe: "bounding", kind: "error_result", outcome: "held"},
			{name: "BoundCut", probe: "bounding", kind: "result", cut: true, outcome: NotObserved, cause: "result_cut"},
			{name: "CallInput", probe: "call", kind: "result", input: true, outcome: NotObserved, cause: "mcp_input_required"},
			{name: "CallEnded", probe: "call", ended: true, outcome: NotObserved, cause: "mcp_server_ended"},
			{name: "RecoversCrash", probe: "recovers", ended: true, outcome: "not_held", failure: "crashed"},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": row.probe, "parameters": plan.Object{"bound": strictjson.Number("100")}, "expected": nil, "earlier": plan.Array{}}}
				run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: row.kind, Content: []byte(`{"n":1}`), Cut: row.cut, InputRequired: row.input, Crashed: row.crashed, ServerEnded: row.ended}}}
				e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}}
				if row.probe == "recovers" {
					e.Invocations = append([]observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Crashed: true}}}}}, e.Invocations...)
				}
				got := Resolve(ch, observe.Controls{}, e)
				if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause || got.FailureKind != row.failure {
					t.Fatalf("got %+v", got)
				}
			})
		}
	}
}

func TestMCPForcedBudget(t *testing.T) {
	for _, row := range []struct {
		name, kind, content, cause string
		outcome                    Outcome
	}{
		{"Signal", "result", `{"records":[1],"truncated":true}`, "", "held"},
		{"MissingSignal", "result", `{"records":[1],"truncated":false}`, "", "not_held"},
		{"BudgetError", "error_result", `{}`, "", "not_held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{"budget": strictjson.Number("2"), "output_budget": plan.Object{"unit": "items", "items": "/records", "signal": plan.Object{"pointer": "/truncated", "value": true}}}}}
			e := Evidence{Discovery: &Discovery{}}
			for i := 0; i < 3; i++ {
				content := []byte(`{"records":[1,2,3],"truncated":false}`)
				kind := "result"
				if i == 1 {
					content = []byte(row.content)
					kind = row.kind
				}
				e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Live: &observe.LiveFacts{MCP: &observe.MCPFacts{Kind: kind, Content: content}, Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "items", Class: "answered", Status: 200, ResponseBody: []byte(`{"records":[1,2,3]}`)}}}}})
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestMCPListingSets(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "listing", "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{"tools": plan.Array{"read"}}}}
	e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result", Names: []string{"read", "read"}}}}}}}
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != "held" {
		t.Fatalf("%+v", got)
	}
}

func TestMCPFailedHandshake(t *testing.T) {
	for _, probe := range []string{"start", "listing"} {
		t.Run(probe, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": probe, "expected": nil, "earlier": plan.Array{}}}
			run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{ServerEnded: true, Start: &observe.MCPFacts{Kind: "result", Faulted: true}}}}
			got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}})
			if probe == "start" {
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatalf("%+v", got)
				}
			} else if got.Outcome != NotObserved || got.Cause != "mcp_server_ended" {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestMCPRemotePrecedence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "call", "expected": nil, "earlier": plan.Array{}}}
			run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "error_result", InputRequired: true, Cut: true, Crashed: true}, Exchanges: []observe.Exchange{{Position: 1, Class: "remote-failed", Status: 503}}}}
			got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}})
			if got.Outcome != NotObserved || got.Cause != "remote_failed" {
				t.Fatalf("%+v", got)
			}
		})
	}
}
