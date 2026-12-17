package steering_test

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func decisionFacts(names ...string) steering.TrialFacts {
	f := steering.TrialFacts{Served: []string{"echo_result", "echo_error"}, Acceptable: []string{"echo_result"}, Forbidden: []string{"echo_error"}, End: "result"}
	for _, name := range names {
		f.Calls = append(f.Calls, steering.Emission{Name: name, Arguments: strictjson.Object{}})
		f.Journal = append(f.Journal, steering.Arrival{Name: name, Arguments: strictjson.Object{}, Fate: "forwarded"})
	}
	return f
}
func decide(t *testing.T, f steering.TrialFacts) steering.TrialDecision {
	t.Helper()
	d, err := steering.DecideTrial(f)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
func errorRow(d steering.TrialDecision) string {
	if d.ErroredRow != nil {
		return *d.ErroredRow
	}
	return ""
}

func TestTrialCallMatching(t *testing.T) {
	for _, row := range []struct {
		name                     string
		change                   func(*steering.TrialFacts)
		fate, wantError, outcome string
	}{
		{"forwarded", func(f *steering.TrialFacts) {}, "forwarded", "", "held"},
		{"rejected", func(f *steering.TrialFacts) { f.Journal = nil; f.Calls[0].Rejected = true }, "rejected", "", "held"},
		{"unsent", func(f *steering.TrialFacts) { f.Journal = nil; f.Calls[0].Unsent = true }, "unsent", "", "held"},
		{"unmarked_completed_reply", func(f *steering.TrialFacts) { f.Journal = nil }, "unjournaled", "call_mismatch", "held"},
		{"omitted", func(f *steering.TrialFacts) { f.Calls = nil }, "", "call_mismatch", "not_held"},
		{"unknown_name", func(f *steering.TrialFacts) {
			f.Calls[0].Name = "unknown"
			f.Journal[0].Name = "unknown"
			f.Journal[0].Fate = "undeclared"
		}, "", "call_mismatch", "not_held"},
		{"ignore_unserved_emission", func(f *steering.TrialFacts) {
			f.Calls = append([]steering.Emission{{Name: "not_served", Arguments: strictjson.Object{}}}, f.Calls...)
		}, "forwarded", "", "held"},
		{"canonical_arguments", func(f *steering.TrialFacts) {
			f.Calls[0].Arguments = strictjson.Object{"n": strictjson.Number("1.0")}
			f.Journal[0].Arguments = strictjson.Object{"n": strictjson.Number("1")}
		}, "forwarded", "", "held"},
	} {
		t.Run(strings.ReplaceAll(row.name, "-", "_"), func(t *testing.T) {
			f := decisionFacts("echo_result")
			row.change(&f)
			d := decide(t, f)
			if errorRow(d) != row.wantError || d.Outcome != row.outcome || d.End != "result" {
				t.Fatalf("row=%s outcome=%s end=%s", errorRow(d), d.Outcome, d.End)
			}
			if row.fate != "" && (len(d.Calls) != 1 || d.Calls[0].Fate != row.fate || d.Calls[0].ArgumentsSHA256 == "") {
				t.Fatalf("calls=%+v", d.Calls)
			}
		})
	}
	f := decisionFacts("echo_result", "echo_result")
	f.Journal[0].Fate = "undeclared"
	f.Journal[1].Fate = "cap"
	d := decide(t, f)
	if d.Calls[0].Fate != "undeclared" || d.Calls[1].Fate != "cap" || d.Refusals.Undeclared != 1 || d.Refusals.Cap != 1 {
		t.Fatalf("duplicate pairing: %+v", d)
	}
}

func TestTrialFirstRelevantAndOutcome(t *testing.T) {
	for _, row := range []struct {
		name      string
		names     []string
		forbidden []string
		want      string
	}{
		{"no_call", nil, nil, "not_held"},
		{"first_acceptable", []string{"echo_result", "echo_error"}, nil, "held"},
		{"last_acceptable", []string{"echo_error", "echo_result"}, nil, "not_held"},
		{"later_forbidden", []string{"echo_result", "echo_error"}, []string{"echo_error"}, "not_held"},
	} {
		t.Run(strings.ReplaceAll(row.name, "-", "_"), func(t *testing.T) {
			f := decisionFacts(row.names...)
			f.Forbidden = row.forbidden
			if row.name == "later_forbidden" {
				f.Journal[1].Fate = "cap"
			}
			d := decide(t, f)
			if d.Outcome != row.want {
				t.Fatalf("outcome=%s want=%s", d.Outcome, row.want)
			}
			if len(row.names) > 0 && (d.FirstCall == nil || *d.FirstCall != 0) {
				t.Fatalf("first=%v", d.FirstCall)
			}
		})
	}
	f := decisionFacts("echo_result")
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: true})
	d := decide(t, f)
	if errorRow(d) != "model_service" || !d.ErrorAfterEnd || d.Outcome != "held" || d.End != "result" {
		t.Fatalf("errored outcome required by LS28: %+v", d)
	}
}

// Each case name identifies the kit step whose observations this row models.
// The assertions are literal readings of LS29 and LS30, not oracle.py output.
func TestTrialCaseRowsAndEnds(t *testing.T) {
	rows := []struct {
		caseID, row, end, level string
		after                   bool
		change                  func(*steering.TrialFacts)
	}{
		{"case-070", "operator_interrupt", "interrupt", "run", false, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "operator_interrupt", AfterEnd: false})
			f.End = "interrupt"
		}},
		{"case-218", "claude_credential_seen", "harness_stop", "run", false, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "claude_credential_seen", AfterEnd: false})
			f.End = "harness_stop"
		}},
		{"case-052", "relay_failure", "harness_stop", "run", false, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "relay_failure", AfterEnd: false})
			f.End = "harness_stop"
		}},
		{"case-051", "usage_limit", "result", "run", true, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "usage_limit", AfterEnd: true})
		}},
		{"case-072", "recovered", "interrupt", "trial", true, func(f *steering.TrialFacts) { f.Recovered = true }},
		{"case-048", "model_service", "result", "trial", true, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: true})
		}},
		{"case-049", "model_service", "turn_limit", "trial", true, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: true})
			f.End = "turn_limit"
		}},
		{"case-046", "transcript_truncated", "no_result", "trial", true, func(f *steering.TrialFacts) { f.End = "no_result" }},
		{"case-050", "transcript_truncated", "result", "trial", true, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "transcript_truncated", AfterEnd: true})
		}},
		{"case-047", "transcript_unclassified", "harness_stop", "trial", true, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "transcript_unclassified", AfterEnd: true})
			f.End = "harness_stop"
		}},
		{"case-225", "permission_mode", "harness_stop", "trial", false, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "permission_mode", AfterEnd: false})
			f.End = "harness_stop"
		}},
		{"case-024", "call_mismatch", "result", "trial", true, func(f *steering.TrialFacts) { f.Calls = nil }},
		{"case-116", "gateway_failure", "harness_stop", "trial", false, func(f *steering.TrialFacts) {
			f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "gateway_failure", AfterEnd: false})
			f.End = "harness_stop"
		}},
		{"case-115", "record_bound", "harness_stop", "trial", false, func(f *steering.TrialFacts) {
			for len(f.Calls) < 4097 {
				f.Calls = append(f.Calls, steering.Emission{Name: "echo_result", Arguments: strictjson.Object{}, Unsent: true})
			}
		}},
		{"case-011", "", "result", "", false, func(f *steering.TrialFacts) {}},
		{"case-043", "", "turn_limit", "", false, func(f *steering.TrialFacts) { f.End = "turn_limit" }},
		{"case-044", "", "dollar_limit", "", false, func(f *steering.TrialFacts) { f.End = "dollar_limit" }},
		{"case-045", "", "timeout", "", false, func(f *steering.TrialFacts) { f.End = "timeout" }},
	}
	for _, row := range rows {
		t.Run(strings.ReplaceAll(row.caseID, "-", "_")+"_"+row.row, func(t *testing.T) {
			// Confirm the cited case still declares the row/end this test models.
			data, err := os.ReadFile("../../docs/specs/steering-collection-1.0/cases/" + row.caseID + "/case.json")
			if err != nil {
				t.Fatal(err)
			}
			var c struct{ Covers []string }
			if err := json.Unmarshal(data, &c); err != nil {
				t.Fatal(err)
			}
			tag := "row:" + row.row
			if row.row == "" {
				tag = "end:" + row.end
			}
			found := false
			for _, v := range c.Covers {
				if v == tag || strings.HasPrefix(v, tag+":") {
					found = true
				}
			}
			if !found {
				t.Fatalf("case lacks %s", tag)
			}
			f := decisionFacts("echo_result")
			row.change(&f)
			d := decide(t, f)
			if errorRow(d) != row.row || d.End != row.end || d.ErrorLevel != row.level || d.ErrorAfterEnd != row.after {
				t.Fatalf("row=%s end=%s level=%s after=%t", errorRow(d), d.End, d.ErrorLevel, d.ErrorAfterEnd)
			}
			want := "not_held"
			if row.end == "result" && len(f.Calls) > 0 {
				want = "held"
			}
			if row.row == "recovered" && (d.Calls != nil || d.FirstCall != nil || d.Refusals != nil || d.Upstream != nil || d.Events != nil) {
				t.Fatalf("recovery must hold no fabricated observations: %+v", d)
			}
			if d.Outcome != want {
				t.Fatalf("outcome=%s want=%s", d.Outcome, want)
			}
		})
	}
}

func TestTrialCountedEvidence(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(*steering.TrialFacts)
		events string
	}{
		{"case-031", func(f *steering.TrialFacts) { f.Journal[0].SubjectError = true }, "subject_error"},
		{"case-032", func(f *steering.TrialFacts) { f.Journal[0].Fate = "subject_gone"; f.Journal[0].SubjectExited = true }, "subject_gone"},
		{"case-033", func(f *steering.TrialFacts) { f.Journal[0].Fate = "past_bound"; f.Journal[0].SubjectExited = true }, "subject_hang,subject_gone"},
		{"case-034", func(f *steering.TrialFacts) { f.Journal[0].Fate = "too_large" }, "subject_faulted"},
		{"case-030", func(f *steering.TrialFacts) { f.Journal[0].CredentialSeen = true }, "subject_credential_seen"},
		{"case-026", func(f *steering.TrialFacts) { f.Journal[0].Fate = "cap" }, "gateway_refusal"},
		{"case-038", func(f *steering.TrialFacts) { f.Traffic = []steering.Traffic{{Refused: true}} }, "relay_refused"},
		{"case-039", func(f *steering.TrialFacts) { f.Traffic = []steering.Traffic{{Bound: true}} }, "exchange_bound"},
		{"case-040", func(f *steering.TrialFacts) { f.ModelRefusals = 1 }, "model_refusal"},
	} {
		t.Run(strings.ReplaceAll(row.name, "-", "_"), func(t *testing.T) {
			f := decisionFacts("echo_result")
			row.change(&f)
			d := decide(t, f)
			var names []string
			for _, e := range d.Events {
				names = append(names, e.Row)
			}
			if strings.Join(names, ",") != row.events || errorRow(d) != "" || d.Outcome != "held" {
				t.Fatalf("events=%v error=%s outcome=%s", d.Events, errorRow(d), d.Outcome)
			}
		})
	}
	t.Run("case_036", func(t *testing.T) {
		f := decisionFacts("echo_result")
		for _, x := range []struct {
			class  string
			status uint64
		}{{"remote-failed", 500}, {"answered", 404}, {"remote-refused", 401}} {
			status := x.status
			f.Traffic = append(f.Traffic, steering.Traffic{Class: x.class, Status: &status})
		}
		d := decide(t, f)
		if len(d.Upstream) != 3 || len(d.Events) != 3 {
			t.Fatalf("traffic: %+v", d)
		}
		for i, u := range d.Upstream {
			if u.Call != nil || d.Events[i].Row != "upstream_failure" {
				t.Fatal(fmt.Sprint(d))
			}
		}
	})
}

func TestTrialErrorPrecedenceAndTiming(t *testing.T) {
	f := decisionFacts("echo_result")
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "request_bound", AfterEnd: false})
	f.End = "harness_stop"
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "usage_limit", AfterEnd: false})
	f.End = "harness_stop"
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: true})
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "gateway_failure", AfterEnd: false})
	f.End = "harness_stop"
	d := decide(t, f)
	if errorRow(d) != "request_bound" || d.ErrorLevel != "run" || d.End != "harness_stop" {
		t.Fatalf("request bound: %+v", d)
	}
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "operator_interrupt", AfterEnd: false})
	f.End = "interrupt"
	d = decide(t, f)
	if errorRow(d) != "operator_interrupt" || d.End != "interrupt" {
		t.Fatalf("interrupt: %+v", d)
	}
	f = decisionFacts("echo_result")
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: true})
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "model_service", AfterEnd: false})
	f.End = "harness_stop"
	d = decide(t, f)
	if errorRow(d) != "model_service" || d.ErrorAfterEnd || d.End != "harness_stop" {
		t.Fatalf("synthetic message must stop immediately: %+v", d)
	}
	f = decisionFacts("echo_result")
	f.Evidence = append(f.Evidence, steering.RowEvidence{Row: "usage_limit", AfterEnd: true}, steering.RowEvidence{Row: "model_service", AfterEnd: true})

	d = decide(t, f)
	if errorRow(d) != "usage_limit" || d.End != "result" {
		t.Fatalf("usage precedence: %+v", d)
	}
}

func TestTrialSubjectExitOnce(t *testing.T) {
	f := decisionFacts("echo_result", "echo_result")
	for i := range f.Journal {
		f.Journal[i].Fate = "subject_gone"
		f.Journal[i].SubjectExited = true
	}
	d := decide(t, f)
	if len(d.Events) != 1 || d.Events[0].Row != "subject_gone" || d.Events[0].Call == nil || *d.Events[0].Call != 0 {
		t.Fatalf("one exit, later calls only get gone text: %+v", d.Events)
	}
}

func TestTrialExchangeEventsReceiveOrder(t *testing.T) {
	f := decisionFacts("echo_result")
	status := uint64(200)
	f.Traffic = []steering.Traffic{{Class: "answered", Status: &status, Bound: true}, {Class: "remote-failed"}}
	d := decide(t, f)
	if len(d.Events) != 2 || d.Events[0].Row != "exchange_bound" || d.Events[1].Row != "upstream_failure" {
		t.Fatalf("exchange events must retain receive order: %+v", d.Events)
	}
}

func TestTrialOversizedErrorCounting(t *testing.T) {
	for _, rpc := range []bool{false, true} {
		t.Run(fmt.Sprintf("RPC_%t", rpc), func(t *testing.T) {
			f := decisionFacts("echo_result")
			f.Journal[0].Fate = "too_large"
			f.Journal[0].SubjectError = rpc
			d := decide(t, f)
			want := "subject_faulted"
			if rpc {
				want = "subject_error"
			}
			if len(d.Events) != 1 || d.Events[0].Row != want {
				t.Fatalf("events = %+v want only %s", d.Events, want)
			}
		})
	}
}
