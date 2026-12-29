//go:build scripted

package corpusrunner

import (
	"strings"
	"testing"
)

func TestStoredStandingComparison(t *testing.T) {
	// QE19/QR5: offline records have no standing; live/replay compare none exactly.
	c, in, _, _ := fixture(t, "case-001")
	r := result{Exit: expectedExit(t, c), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"]}}
	fillOfflineRecordFixture(c, r.Record)
	assertError(t, compareResult(c, in, r), "")
	r.Record["standing"] = nil
	assertError(t, compareResult(c, in, r), "offline differences do not match inventory: case-001")
	for _, mode := range []string{"live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-468")
			c.Input.Mode = mode
			r := result{Exit: expectedExit(t, c), MachineHost: object(c.Expect["host"]), BinaryCommit: "unknown", Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": "none"}}
			assertError(t, compareResult(c, in, r), "")
			r.Record["standing"] = "flagged"
			assertError(t, compareResult(c, in, r), "stored standing differs")
		})
	}
}

func TestStoredPromotionOrder(t *testing.T) {
	// QE27: statement arrays keep their order, as the retired promotion lists did.
	c, in, _, _ := fixture(t, "case-158")
	r := result{Exit: expectedExit(t, c), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"]}}
	fillOfflineRecordFixture(c, r.Record)
	assertError(t, compareResult(c, in, r), "")
	statements := append([]any{}, list(r.Record["statements"])...)
	if len(statements) < 2 {
		t.Fatal("fixture must have multiple statements")
	}
	statements[0], statements[1] = statements[1], statements[0]
	r.Record["statements"] = statements
	assertError(t, compareResult(c, in, r), "offline differences do not match inventory: case-158")
}

func TestBaselineStandingComparison(t *testing.T) {
	// QE19/QR5: only a baseline actually written by an anchor is compared.
	for _, name := range []string{"Entry", "Missing"} {
		t.Run(name, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-468")
			c.Input.Request = "anchor"
			baseline := map[string]any{"standings": clone(t, object(object(c.Expect["baseline_standing"])["entries"]))}
			r := result{Exit: expectedExit(t, c), MachineHost: object(c.Expect["host"]), BinaryCommit: "unknown", Baseline: baseline, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"]}}
			assertError(t, compareResult(c, in, r), "")
			want := "baseline standing differs"
			if name == "Missing" {
				r.Baseline = nil
				r.ComparedBaseline = baseline
				want = "written baseline missing"
			} else {
				for _, v := range object(baseline["standings"]) {
					object(v)["grade_id"] = "wrong"
					break
				}
			}
			assertError(t, compareResult(c, in, r), want)
		})
	}
}

func TestMachineFactsSubstitution(t *testing.T) {
	// QE19

	// QE19: only independently read machine and build facts replace expectations.
	c, in, _, _ := fixture(t, "case-069")
	host := map[string]any{"os_version": "independent", "os_build": nil, "arch": nil}
	rules := clone(t, object(c.Expect["rules"]))
	commit := strings.Repeat("a", 40)
	rules["commit"], rules["reason"] = commit, "no_match"
	r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: commit, RuleFacts: rules, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": host}}
	fillOfflineRecordFixture(c, r.Record)
	r.Record["rules"] = rules
	assertError(t, compareResult(c, in, r), "")
	r.Record["host"] = map[string]any{"os_version": "independenT", "os_build": nil, "arch": nil}
	assertError(t, compareResult(c, in, r), "stored host differs")
}

func TestMachineBaselineSubstitution(t *testing.T) {
	// QE19

	// QR5/QR22: offline baselines carry rules provenance and no per-entry host
	// standing, regardless of which measured results or carried entries they hold.
	for _, status := range []string{"held_crediting", "held_non_crediting", "failed", "failed_expected", "out_of_scope", "unobserved"} {
		t.Run(status, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-069")
			c.Input.Request = "anchor"
			c.Expect = clone(t, c.Expect)
			host := map[string]any{"os_version": "independent", "os_build": "BUILD", "arch": "arm64"}
			commit := strings.Repeat("a", 40)
			rules := clone(t, object(c.Expect["rules"]))
			rules["commit"], rules["reason"] = commit, "no_match"
			output := clone(t, object(c.Expect["judge_output"]))
			output["checks"] = []any{map[string]any{"id": "measured", "result": status}, map[string]any{"id": "outside", "result": "out_of_scope"}}
			output["anchor"] = map[string]any{"result": "anchored"}
			c.Expect["judge_output"] = output
			baseline := map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "rules": map[string]any{"judge": object(rules["judge"])["digest"], "conformance": object(rules["conformance"])["digest"], "approved": nil}}
			r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: commit, RuleFacts: rules, Baseline: baseline, Record: map[string]any{"judge_input": in, "judge_output": output, "judge_rejected": false, "host": host}}
			fillOfflineRecordFixture(c, r.Record)
			r.Record["rules"] = rules
			assertError(t, compareResult(c, in, r), "")
			baseline["standings"] = map[string]any{"outside": host}
			assertError(t, compareResult(c, in, r), "offline differences do not match inventory: case-069")
		})
	}
}
