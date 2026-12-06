package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

func TestMCPSharedCalls(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			sub := plan.Object{"declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{"mcp": plan.Object{"start_budget_seconds": strictjson.Number("7"), "tools": plan.Array{plan.Object{"name": "read", "needs_credential": true, "budget_seconds": strictjson.Number("3")}}}}}
			start := plan.ServerStartKey(nil, "mcp", 1)
			valid := plan.ToolCallKey(start, "read", plan.Object{}, 1)
			invalid := plan.ToolCallKey(start, "read", plan.Object{"invalid": true}, 2)
			recover := plan.ToolCallKey(start, "read", plan.Object{}, 3)
			makeCheck := func(id, probe string, keys ...plan.Object) plan.Check {
				return plan.Check{ID: id, Mode: mode, Subject: sub, Keys: keys, Preimage: plan.Object{"family": "mcp", "probe": probe, "invocation": plan.Object{"tool": "read"}, "parameters": plan.Object{"bound": strictjson.Number("10")}, "expected": nil, "earlier": plan.Array{}}}
			}
			checks := []plan.Check{{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "expected": nil, "earlier": plan.Array{}}}, makeCheck("call", "call", valid), makeCheck("bound", "bounding", valid), makeCheck("invalid", "invalid", invalid), makeCheck("recovers", "recovers", invalid, recover)}
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				kind := "result"
				if reflect.DeepEqual(k, observe.Key(invalid)) {
					kind = "error_result"
				}
				r.Live.MCP = &observe.MCPFacts{Kind: kind, Content: []byte("ok")}
				return r
			}}
			got, err := CollectLive(plan.Plan{Checks: checks}, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(stub.keys) != 4 {
				t.Fatalf("calls=%d", len(stub.keys))
			}
			for _, ch := range got {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s: %+v", ch.Plan.ID, ch.Result)
				}
			}
			if stub.homes[1] == "" || stub.homes[1] != stub.homes[2] || stub.homes[2] != stub.homes[3] {
				t.Fatal("session home changed")
			}
			for _, in := range stub.inputs[1:] {
				if in.Credentials != "supplied" {
					t.Fatal("credential missing")
				}
			}
			if invocationBudget(checks[4], recover) != strictjson.Number("3") || invocationBudget(checks[1], start) != strictjson.Number("7") {
				t.Fatal("MCP budgets omitted")
			}
		})
	}
}
