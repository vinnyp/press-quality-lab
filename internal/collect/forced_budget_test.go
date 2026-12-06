package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestForcedBudgetFreshHomes(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			sub := plan.Object{"declared_count": strictjson.Number("0"), "commands": plan.Array{}, "runbooks": plan.Array{}, "live": plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "read", "needs_credential": true, "budget_seconds": strictjson.Number("3")}}}}}
			ch := plan.Check{ID: "budget", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"tool": "read"}, "parameters": plan.Object{"budget": strictjson.Number("2"), "output_budget": plan.Object{"unit": "items", "items": "/records", "signal": plan.Object{"pointer": "/truncated", "value": true}}}}}
			for i := 2; i <= 4; i++ {
				ch.Keys = append(ch.Keys, plan.ToolCallKey(plan.ServerStartKey(nil, "mcp", i), "read", plan.Object{}, 1))
			}
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte(`{"records":[1,2,3]}`)}
				if discoveryObject(k["start"])["occurrence"] == strictjson.Number("3") {
					r.Live.MCP.Content = []byte(`{"records":[1],"truncated":true}`)
				}
				return r
			}}
			discovery := plan.Check{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
			got, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, ch}}, stub, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got[1].Result.Outcome != decide.Outcome("held") {
				t.Fatalf("%+v", got)
			}
			if len(stub.homes) != 4 {
				t.Fatalf("homes %v", stub.homes)
			}
			seen := map[string]bool{}
			for _, h := range stub.homes[1:] {
				if h == "" || seen[h] {
					t.Fatalf("homes %v", stub.homes)
				}
				seen[h] = true
			}
		})
	}
}
