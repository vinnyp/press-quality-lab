package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestForcedBudgetPlacement(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		for _, setting := range []string{"argument", "env"} {
			t.Run(string(mode)+"_"+setting, func(t *testing.T) {
				in := liveFixture(t, "case-184")
				in.Mode = mode
				m := obj(obj(in.Subject["live"])["mcp"])
				m["output_budget"] = Object{"setting": Object{setting: "limit"}, "unit": "items", "items": "/records", "tool": obj(arr(m["tools"])[0])["name"], "arguments": Object{"limit": number(99)}, "budget_part": nil, "signal": Object{"pointer": "/truncated", "value": true}}
				ch := findLive(t, mustLive(t, in), "mcp", "forced_budget", nil)
				if len(ch.Keys) != 3 || ch.Preimage["budget_seconds"] != nil {
					t.Fatalf("%+v", ch)
				}
				for i, key := range ch.Keys {
					start := obj(key["start"])
					if start["occurrence"] != number(i+2) {
						t.Fatalf("start %v", start)
					}
					want := strictjson.Number("99")
					if setting == "argument" && i == 1 {
						want = "2"
					}
					if obj(key["arguments"])["limit"] != want {
						t.Fatalf("arguments %v", key)
					}
				}
			})
		}
	}
}
