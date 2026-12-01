//go:build scripted

package corpusrunner

import (
	"strings"
	"testing"
)

func TestStoredStandingComparison(t *testing.T) {
	// QE19: QR3 fields compare exactly, including order and one-byte changes.
	c, in, _, _ := fixture(t, "case-001")
	r := result{Exit: expectedExit(t, c), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": clone(t, object(c.Expect["host"])), "standing": clone(t, object(c.Expect["standing"]))}}
	assertError(t, compareResult(c, in, r), "")
	object(r.Record["standing"])["binary_commit"] = "unknowN"
	assertError(t, compareResult(c, in, r), "stored standing differs")
}

func TestStoredPromotionOrder(t *testing.T) {
	// QR3/QE19: promotion arrays retain list order, rather than comparing as sets.
	c, in, _, _ := fixture(t, "case-158")
	r := result{Exit: expectedExit(t, c), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": clone(t, object(c.Expect["standing"]))}}
	assertError(t, compareResult(c, in, r), "")
	refs := list(object(r.Record["standing"])["promotions"])
	if len(refs) < 2 {
		t.Fatal("fixture must have multiple promotions")
	}
	refs[0], refs[1] = refs[1], refs[0]
	assertError(t, compareResult(c, in, r), "stored standing differs")
}

func TestBaselineStandingComparison(t *testing.T) {
	// QE19: only a baseline actually written by an anchor is compared.
	for _, name := range []string{"Entry", "Missing"} {
		t.Run(name, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-172")
			c.Input.Request = "anchor"
			baseline := map[string]any{"standings": clone(t, object(object(c.Expect["baseline_standing"])["entries"]))}
			r := result{Exit: expectedExit(t, c), Baseline: baseline, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"]}}
			assertError(t, compareResult(c, in, r), "")
			want := "baseline standing differs"
			if name == "Missing" {
				r.Baseline = nil
				r.ComparedBaseline = baseline
				want = "written baseline missing"
			} else {
				for _, v := range object(baseline["standings"]) {
					object(v)["os_build"] = "TEST2"
					break
				}
			}
			assertError(t, compareResult(c, in, r), want)
		})
	}
}

func TestMachineFactsSubstitution(t *testing.T) {
	// QE19: only the stated machine facts replace a real case's expectations.
	c, in, _, _ := fixture(t, "case-069")
	host := map[string]any{"os_version": "independent", "os_build": nil, "arch": nil}
	recorded := clone(t, object(c.Expect["standing"]))
	recorded["binary_commit"] = strings.Repeat("a", 40)
	r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: strings.Repeat("a", 40), Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": host, "standing": recorded}}
	assertError(t, compareResult(c, in, r), "")
	r.Record["host"] = map[string]any{"os_version": "independenT", "os_build": nil, "arch": nil}
	assertError(t, compareResult(c, in, r), "stored host differs")
}

func TestMachineBaselineSubstitution(t *testing.T) {
	// QE19: substitute the four measured results only; carried entries retain their recorded facts.
	for _, status := range []string{"held_crediting", "held_non_crediting", "failed", "failed_expected", "out_of_scope", "unobserved"} {
		t.Run(status, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-069")
			c.Input.Request = "anchor"
			c.Expect = clone(t, c.Expect)
			host := map[string]any{"os_version": "independent", "os_build": "BUILD", "arch": "arm64"}
			commit := strings.Repeat("a", 40)
			recorded := clone(t, object(c.Expect["standing"]))
			recorded["binary_commit"] = commit
			entry := map[string]any{"standing": "flagged", "os_version": nil, "os_build": nil, "arch": nil, "promotions": []any{}}
			c.Expect["baseline_standing"] = map[string]any{"overall": "flagged", "withdrawn": []any{}, "entries": map[string]any{"measured": clone(t, entry), "outside": clone(t, entry)}}
			output := clone(t, object(c.Expect["judge_output"]))
			output["checks"] = []any{map[string]any{"id": "measured", "result": status}, map[string]any{"id": "outside", "result": "out_of_scope"}}
			c.Expect["judge_output"] = output
			measured := clone(t, entry)
			if status != "out_of_scope" && status != "unobserved" {
				for k, v := range host {
					measured[k] = v
				}
			}
			r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: commit, Baseline: map[string]any{"standings": map[string]any{"measured": measured, "outside": clone(t, entry)}}, Record: map[string]any{"judge_input": in, "judge_output": output, "judge_rejected": false, "host": host, "standing": recorded}}
			assertError(t, compareResult(c, in, r), "")
			object(object(r.Baseline["standings"])["outside"])["os_version"] = "independent"
			assertError(t, compareResult(c, in, r), "baseline standing differs")
		})
	}
}
