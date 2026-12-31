//go:build scripted

package corpusrunner

import (
	"strings"
	"testing"
)

func TestResultRuleSubstitution(t *testing.T) {
	rules := map[string]any{"commit": strings.Repeat("a", 40)}
	for _, present := range []bool{false, true} {
		report := map[string]any{"rules": nil, "host": "not_determined"}
		if present {
			report["rules"] = map[string]any{"commit": "unknown"}
		}
		substituteResultRules(report, rules)
		if present && object(report["rules"])["commit"] != rules["commit"] || !present && report["rules"] != nil || report["host"] != "not_determined" {
			t.Fatal(report)
		}
	}
}
