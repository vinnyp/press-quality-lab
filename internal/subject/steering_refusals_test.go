package subject

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

// LS1 and LS4 apply at the shared reader boundary, before any mode fixes checks.
// QS2, QS3, LS1, LS4: versions 1.2, 1.3, 1.4 and 1.5 accept steering and reject conflicting declarations.
func TestSteeringRefusalBoundaries(t *testing.T) {
	for _, row := range []struct {
		name, rule string
		change     func(File, File, File)
	}{
		{"version12", "", func(s, tool, safe File) { s["subject_file_version"] = "1.2" }},
		{"version13", "", func(s, tool, safe File) {}},
		{"version14", "", func(s, tool, safe File) { s["subject_file_version"] = "1.4" }},
		{"version15", "", func(s, tool, safe File) { s["subject_file_version"] = "1.5" }},
		{"version14_malformed", "QS2", func(s, tool, safe File) {
			s["subject_file_version"] = "1.4"
			obj(s["steering"])["unknown"] = true
		}},
		{"version14_conflict", "QS2", func(s, tool, safe File) {
			s["subject_file_version"] = "1.4"
			tool["must_not_run"] = "requires personal input"
		}},
		{"excluded_marked", "QS2", func(s, tool, safe File) { tool["must_not_run"] = "requires personal input" }},
		{"excluded_unmarked", "", func(s, tool, safe File) {
			tool["must_not_run"] = "requires personal input"
			obj(s["steering"])["live_safe"] = strictjson.Array{}
		}},
		{"false_vs_true", "QS2", func(s, tool, safe File) {
			tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
		}},
		{"true_vs_false", "QS2", func(s, tool, safe File) {
			tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, false
			safe["destructive"] = true
		}},
		{"both_true", "", func(s, tool, safe File) {
			tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
			safe["destructive"] = true
		}},
		{"both_false", "", func(s, tool, safe File) { tool["destructive"] = false }},
		{"steering_only", "", func(s, tool, safe File) {
			tool["remote_effect"], tool["remote_safe"] = "writes", true
			safe["destructive"] = true
		}},
		{"conformance_only", "", func(s, tool, safe File) {
			tool["remote_effect"], tool["remote_safe"], tool["destructive"] = "writes", true, true
			obj(s["steering"])["live_safe"] = strictjson.Array{}
		}},
		{"steering_placeholder", "QS2", func(s, tool, safe File) { safe["destructive"] = File{"placeholder": "State whether destructive."} }},
		{"conformance_placeholder", "QS5", func(s, tool, safe File) { tool["destructive"] = File{"placeholder": "State whether destructive."} }},
		{"effect_placeholder_false", "", func(s, tool, safe File) { tool["remote_effect"] = File{"placeholder": "State the effect."} }},
		{"effect_placeholder_true", "QS2", func(s, tool, safe File) {
			tool["remote_effect"] = File{"placeholder": "State the effect."}
			safe["destructive"] = true
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := version13Fixture(t)
			tool := v13Tool()
			safe := File{"tool": "read", "destructive": false}
			obj(s["live"])["mcp"] = v13MCP(tool)
			s["steering"] = File{"steering_version": "1.0", "model": "synthetic-model", "credential": File{"env": "SYNTHETIC_AGENT_KEY", "kind": "subscription"}, "estimate": "1", "live_safe": strictjson.Array{safe}, "prompts": strictjson.Array{File{"name": "read_data", "text": "Read the data.", "acceptable": strictjson.Array{"read"}, "forbidden": strictjson.Array{}}}}
			checkFixture(t, s, "")
			row.change(s, tool, safe)
			t.Run("changed", func(t *testing.T) { checkFixture(t, s, row.rule) })
		})
	}
}
