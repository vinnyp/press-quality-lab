//go:build scripted

package corpusrunner

import "testing"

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
	// QR5/QE19: both the overall label and per-entry values are checked.
	for _, name := range []string{"Entry", "Overall"} {
		t.Run(name, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-172")
			var baseline map[string]any
			read(t, kit+"/cases/case-172/baseline.json", &baseline)
			r := result{Exit: expectedExit(t, c), Baseline: baseline, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"]}}
			assertError(t, compareResult(c, in, r), "")
			if name == "Overall" {
				c.Expect = clone(t, c.Expect)
				object(c.Expect["baseline_standing"])["overall"] = "flagged"
			} else {
				for _, v := range object(baseline["standings"]) {
					object(v)["os_build"] = "TEST2"
					break
				}
			}
			assertError(t, compareResult(c, in, r), "baseline standing differs")
		})
	}
}

func TestMachineFactsSubstitution(t *testing.T) {
	// QE19: only the stated machine facts replace a real case's expectations.
	c, in, _, _ := fixture(t, "case-069")
	host := map[string]any{"os_version": "independent", "os_build": nil, "arch": nil}
	recorded := clone(t, object(c.Expect["standing"]))
	recorded["binary_commit"] = "unknown"
	r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: "unknown", Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": host, "standing": recorded}}
	assertError(t, compareResult(c, in, r), "")
	r.Record["host"] = map[string]any{"os_version": "independenT", "os_build": nil, "arch": nil}
	assertError(t, compareResult(c, in, r), "stored host differs")
}
