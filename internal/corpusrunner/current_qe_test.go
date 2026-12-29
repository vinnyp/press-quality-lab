//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"strings"
	"testing"
)

// QE19: independently supplied build facts govern all three compared outputs.
// Reuse a complete case and judge input, rather than constructing check lists.
// Each wrong nested member must fail even when every other member agrees.
func TestCurrentIndependentRulesComparison(t *testing.T) {
	// QE19

	for _, surface := range []string{"record", "report", "baseline"} {
		fields := []string{"commit", "reason", "approved", "judge", "conformance", "steering"}
		if surface == "baseline" {
			fields = []string{"approved", "judge", "conformance"}
		}
		for _, field := range fields {
			t.Run(surface+"_"+field, func(t *testing.T) {
				c, in, _, _ := fixture(t, "case-069")
				c.Input.Request = "anchor"
				host := map[string]any{"os_version": "independent", "os_build": "BUILD", "arch": "arm64"}
				rules := clone(t, object(c.Expect["rules"]))
				rules["commit"], rules["reason"] = strings.Repeat("a", 40), "no_match"
				output := clone(t, object(c.Expect["judge_output"]))
				output["anchor"] = map[string]any{"result": "anchored"}
				c.Expect["judge_output"] = output
				baseline := map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "rules": map[string]any{"judge": object(rules["judge"])["digest"], "conformance": object(rules["conformance"])["digest"], "approved": nil}}
				report := clone(t, object(c.Expect["report"]))
				report["host"], report["rules"] = host, clone(t, rules)
				r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: strings.Repeat("a", 40), RuleFacts: rules, Baseline: baseline, ReportExpected: true, Record: map[string]any{"judge_input": in, "judge_output": output, "judge_rejected": false, "host": host}}
				fillOfflineRecordFixture(c, r.Record)
				r.Record["rules"] = clone(t, rules)
				encode := func() {
					t.Helper()
					raw, err := json.Marshal(report)
					if err != nil {
						t.Fatal(err)
					}
					r.Stderr = string(raw) + "\n"
				}
				encode()
				if err := compareResult(c, in, r); err != nil {
					t.Fatal("matching independent control", err)
				}
				target := object(r.Record["rules"])
				if surface == "report" {
					target = object(report["rules"])
				}
				if surface == "baseline" {
					target = object(baseline["rules"])
				}
				if surface != "baseline" && (field == "judge" || field == "conformance" || field == "steering") {
					object(target[field])["digest"] = strings.Repeat("0", 64)
				} else {
					target[field] = "wrong"
				}
				encode()
				wantError := "offline differences do not match inventory: case-069"
				if surface == "report" {
					wantError = "report differs"
				}
				assertError(t, compareResult(c, in, r), wantError)
				if rules["commit"] != strings.Repeat("a", 40) || rules["approved"] != nil {
					t.Fatal("actual output changed independent oracle")
				}
			})
		}
	}
}
