package collect

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type mcpCloseSource struct {
	*liveStub
	events []string
}

func (s *mcpCloseSource) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	if family, ok := k["family"].(string); ok {
		s.events = append(s.events, family)
	} else {
		s.events = append(s.events, "mcp")
	}
	r, err := s.liveStub.Invoke(k, spec, in)
	if r.Live != nil {
		r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte("ok")}
	}
	return r, err
}
func (s *mcpCloseSource) CloseMCP() error { s.events = append(s.events, "close"); return nil }

func TestMCPCloseOrder(t *testing.T) {
	sub := plan.Object{"declared_count": strictjson.Number("0"), "runbooks": plan.Array{}, "commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}, "mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "read"}}}}}
	pre := func(f string) plan.Object {
		return plan.Object{"family": f, "probe": nil, "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}, "args": plan.Array{}}}
	}
	mcp := pre("mcp")
	mcp["probe"] = "call"
	mcp["invocation"] = plan.Object{"tool": "read"}
	checks := []plan.Check{
		{ID: "discovery", Mode: plan.LiveMode, Subject: sub, Preimage: pre("discovery")},
		{ID: "call", Mode: plan.LiveMode, Subject: sub, Preimage: mcp, Keys: []plan.Object{plan.ToolCallKey(plan.ServerStartKey(nil, "mcp", 1), "read", plan.Object{}, 1)}},
		{ID: "bare", Mode: plan.LiveMode, Subject: sub, Preimage: pre("bare"), Keys: []plan.Object{plan.ProbeKey("bare", nil, plan.Array{}, 1)}},
	}
	source := &mcpCloseSource{liveStub: &liveStub{t: t}}
	got, err := CollectLive(plan.Plan{Checks: checks}, source, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	for _, ch := range got {
		if ch.Result.Outcome != "held" {
			t.Fatalf("%s: %+v", ch.Plan.ID, ch.Result)
		}
	}
	want := []string{"discovery", "mcp", "close", "bare", "close"}
	if !reflect.DeepEqual(source.events, want) {
		t.Fatalf("events %v want %v", source.events, want)
	}
}
