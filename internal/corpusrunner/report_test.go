//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestReportComparison(t *testing.T) {
	for _, row := range []struct{ name, report, want string }{
		{"Held", "", ""},
		{"Missing", "diagnostic\n", "report missing or invalid"},
		{"Different", "{}\n", "report differs"},
		{"Trailing", "TAIL", "report missing or invalid"},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-001")
			raw, err := json.Marshal(c.Expect["report"])
			if err != nil {
				t.Fatal(err)
			}
			text := "earlier diagnostic\n" + string(raw) + "\n"
			if row.name == "Trailing" {
				text = string(raw) + " {}\n"
			} else if row.report != "" {
				text = row.report
			}
			r := result{Exit: expectedExit(t, c), Stderr: text, ReportExpected: true, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": c.Expect["host"], "standing": c.Expect["standing"]}}
			fillOfflineRecordFixture(c, r.Record)
			assertError(t, compareResult(c, in, r), row.want)
		})
	}
}

func TestReportMachineFactsSubstitution(t *testing.T) {
	// QE19

	for _, field := range []string{"host", "binary_commit"} {
		t.Run(field, func(t *testing.T) {
			c, in, _, _ := fixture(t, "case-069")
			host := map[string]any{"os_version": "independent", "os_build": nil, "arch": nil}
			recorded := clone(t, object(c.Expect["rules"]))
			commit := strings.Repeat("a", 40)
			recorded["commit"], recorded["reason"] = commit, "no_match"
			report := clone(t, object(c.Expect["report"]))
			report["host"] = host
			report["rules"] = clone(t, recorded)
			r := result{Exit: expectedExit(t, c), MachineHost: host, BinaryCommit: commit, RuleFacts: recorded, ReportExpected: true, Record: map[string]any{"judge_input": in, "judge_output": c.Expect["judge_output"], "judge_rejected": false, "host": host, "standing": recorded}}
			fillOfflineRecordFixture(c, r.Record)
			r.Record["rules"] = recorded
			raw, err := json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			r.Stderr = string(raw) + "\n"
			assertError(t, compareResult(c, in, r), "")
			if field == "host" {
				report["host"] = map[string]any{"os_version": "wrong", "os_build": nil, "arch": nil}
			} else {
				object(report["rules"])["commit"] = "wrong"
			}
			raw, err = json.Marshal(report)
			if err != nil {
				t.Fatal(err)
			}
			r.Stderr = string(raw) + "\n"
			assertError(t, compareResult(c, in, r), "report differs")
		})
	}
}
