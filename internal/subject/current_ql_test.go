package subject

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// LS1 LS3 QL9: version 1.5 accepts steering with and without live; only an
// actual MCP declaration activates prompt-name and LS4 tool consistency rules.
func TestCurrentQLSteeringDeclarations(t *testing.T) {
	for _, row := range []string{"declared", "absent", "absent_prompt", "absent_safe", "none", "placeholder", "unknown_prompt", "excluded_safe", "destructive_conflict", "malformed"} {
		t.Run(row, func(t *testing.T) {
			s := version15Fixture(t)
			tool := v13Tool()
			obj(s["live"])["mcp"] = v13MCP(tool)
			safe := File{"tool": "read", "destructive": false}
			prompt := File{"name": "read_data", "text": "Read data.", "acceptable": strictjson.Array{"read"}, "forbidden": strictjson.Array{}}
			s["steering"] = File{"steering_version": "1.0", "model": "synthetic-model", "credential": File{"env": "SYNTHETIC_AGENT_KEY", "kind": "subscription"}, "estimate": "1", "live_safe": strictjson.Array{safe}, "prompts": strictjson.Array{prompt}}
			checkFixture(t, s, "")
			want := ""
			switch row {
			case "absent":
				delete(s, "live")
				prompt["acceptable"] = strictjson.Array{"undeclared"}
				safe["tool"], safe["destructive"] = "undeclared", true
			case "absent_prompt":
				delete(s, "live")
				prompt["acceptable"] = strictjson.Array{"undeclared"}
				obj(s["steering"])["live_safe"] = strictjson.Array{}
			case "absent_safe":
				delete(s, "live")
				safe["destructive"] = true
			case "none":
				obj(s["live"])["mcp"] = "none"
				safe["destructive"] = true
				prompt["acceptable"] = strictjson.Array{"undeclared"}
			case "placeholder":
				obj(s["live"])["mcp"] = File{"placeholder": "Declare MCP."}
				safe["destructive"] = true
				prompt["acceptable"] = strictjson.Array{"undeclared"}
			case "unknown_prompt":
				prompt["acceptable"] = strictjson.Array{"undeclared"}
				want = "QS2"
			case "excluded_safe":
				tool["must_not_run"] = "Needs personal input"
				want = "QS2"
			case "destructive_conflict":
				safe["destructive"] = true
				want = "QS2"
			case "malformed":
				obj(s["steering"])["steering_version"] = "1.3"
				want = "QS2"
			}
			t.Run("changed", func(t *testing.T) { checkFixture(t, s, want) })
		})
	}
}

// QL12: all three formerly version-limited tool members remain available in 1.5.
func TestCurrentQLToolMembers(t *testing.T) {
	for _, row := range []string{"destructive", "rows", "must_not_run", "command_must_not_run"} {
		t.Run(row, func(t *testing.T) {
			s := version15Fixture(t)
			tool := v13Tool()
			obj(s["live"])["mcp"] = v13MCP(tool)
			checkFixture(t, s, "")
			switch row {
			case "destructive":
				tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
			case "rows":
				tool["rows"] = File{"live": File{"source": "text", "format": "ndjson", "pointer": ""}, "may_be_empty": "empty account"}
			case "command_must_not_run":
				command := v13Entry()
				command["must_not_run"] = "Needs personal input"
				delete(command, "calls")
				delete(command, "cost_per_call")
				obj(s["live"])["commands"] = strictjson.Array{command}
			case "must_not_run":
				tool["must_not_run"] = "Needs personal input"
				delete(tool, "calls")
				delete(tool, "cost_per_call")
				delete(tool, "arguments")
				delete(tool, "budget_seconds")
			}
			checkFixture(t, s, "")
		})
	}
}

// QL20: the API command bound and its must_not_run exclusion apply to 1.5 too.
func TestCurrentQLCommandBound(t *testing.T) {
	testExcludedCommandBound(t, "1.5")
}
