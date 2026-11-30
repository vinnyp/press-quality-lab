package main

import (
	"strings"
	"testing"
)

// QR9: this test checks the clause's behavior.
func TestRunEvents(t *testing.T) {
	for _, row := range []struct{ name, events, want string }{
		{"Passed", `{"Action":"run","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}`, "passed"},
		{"SkippedChild", `{"Action":"run","Test":"TestControl"}
{"Action":"skip","Test":"TestControl/Child"}
{"Action":"pass","Test":"TestControl"}`, "not_evaluated"},
		{"Missing", `{"Action":"run","Test":"TestOther"}
{"Action":"pass","Test":"TestOther"}`, "not_evaluated"},
		{"NoTests", `{"Action":"pass"}`, "not_evaluated"},
		{"Malformed", `{"Action":"run","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}
invalid`, "failed"},
		{"OtherTopLevel", `{"Action":"run","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}
{"Action":"pass","Test":"TestOther"}`, "failed"},
		{"DuplicatePass", `{"Action":"run","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}`, "failed"},
		{"PackageFailure", `{"Action":"run","Test":"TestControl"}
{"Action":"pass","Test":"TestControl"}
{"Action":"fail"}`, "failed"},
		{"Failed", `{"Action":"run","Test":"TestControl"}
{"Action":"fail","Test":"TestControl"}`, "failed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := readRun(strings.NewReader(row.events), "TestControl", nil)
			if err != nil || got != row.want {
				t.Fatalf("result=%s err=%v", got, err)
			}
		})
	}
}

// QR9: this test checks the clause's behavior.
func TestRunCounts(t *testing.T) {
	runs := make([]string, 25)
	for i := range runs {
		runs[i] = "passed"
	}
	if got := summarizeRuns("control", runs); got.Result != "passed" || got.PassingRuns != 25 {
		t.Fatalf("%+v", got)
	}
	runs[24] = "failed"
	if got := summarizeRuns("control", runs); got.Result != "failed" || got.PassingRuns != 24 {
		t.Fatalf("%+v", got)
	}
	runs[24] = "not_evaluated"
	if got := summarizeRuns("control", runs); got.Result != "not_evaluated" || got.PassingRuns != 24 {
		t.Fatalf("%+v", got)
	}
}

// QR9: this test checks the clause's behavior.
func TestSingleRunSummary(t *testing.T) {
	for _, result := range []string{"passed", "failed", "not_evaluated"} {
		got := summarizeRuns("control", []string{result})
		count := 0
		if result == "passed" {
			count = 1
		}
		if got.ID != "control" || got.Result != result || got.PassingRuns != count {
			t.Fatalf("%+v", got)
		}
	}
}
