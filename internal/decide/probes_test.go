package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QO5, QP16, QP17, QP18: assertions below cover the rules named in the proof ledger.
func TestProbeRows(t *testing.T) {
	good := observe.Run{Markers: observe.Markers{Confinement: true}}
	reject := good
	reject.End.Code = 2
	crash := reject
	crash.Stderr = []byte("panic: bad\ngoroutine 1 [running]:\n")
	cut := reject
	cut.StderrCut = true
	named := reject
	named.Stdout = []byte("pql-no-such-flag-7b3e")
	stdoutCut := reject
	stdoutCut.StdoutCut = true
	for _, row := range []struct {
		name, probe    string
		run            observe.Run
		outcome        Outcome
		failure, cause string
	}{
		{"unknown_zero", "unknown_flag", good, "not_held", "wrong_exit", ""},
		{"unknown_crash", "unknown_flag", crash, "not_held", "crashed", ""},
		{"unknown_success", "unknown_flag", observe.Run{Markers: good.Markers, End: observe.End{Code: 3}}, NotObserved, "", "rejection_is_success"},
		{"unknown_cut", "unknown_flag", cut, NotObserved, "", "stream_cut"},
		{"unknown_held", "unknown_flag", reject, "held", "", ""},
		{"named_precondition", "flag_named", good, NotObserved, "", "flag_check_not_held"},
		{"named_stdout", "flag_named", named, "held", "", ""},
		{"named_cut", "flag_named", stdoutCut, NotObserved, "", "stream_cut"},
		{"named_missing", "flag_named", reject, "not_held", "predicate", ""},
		{"long_crash", "long_argument", crash, "not_held", "crashed", ""},
		{"long_cut", "long_argument", cut, NotObserved, "", "stream_cut"},
		{"long_held", "long_argument", reject, "held", "", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Preimage: plan.Object{"probe": row.probe, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("3")}}}}
			got := level7(ch, passing(), Evidence{Invocations: []observe.Invocation{{Run: good}, {Run: row.run}}})
			wantReason := Reason("")
			if row.outcome == NotObserved {
				wantReason = "precondition_unmet"
				if row.cause == "stream_cut" {
					wantReason = "harness_fault"
				}
			}
			if got.Reason != wantReason || got.Outcome != row.outcome || got.FailureKind != row.failure || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}

// QO7, QP15: assertions below cover the rules named in the proof ledger.
func TestProbeRunPrecedence(t *testing.T) {
	good := observe.Run{Markers: observe.Markers{Confinement: true}}
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		for _, position := range []int{0, 1} {
			for _, row := range []struct {
				name           string
				run            observe.Run
				outcome        Outcome
				reason         Reason
				failure, cause string
			}{
				{"kill", observe.Run{Markers: good.Markers, End: observe.End{Signal: 9}}, "not_held", "", "crashed", ""},
				{"budget", observe.Run{Markers: good.Markers, End: observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}}, "not_held", "", "over_budget", ""},
				{"fault", observe.Run{Markers: good.Markers, End: observe.End{Signal: 9, EngineKilled: true}}, NotObserved, "harness_fault", "", ""},
				{"start", observe.Run{Markers: observe.Markers{Confinement: true, CouldNotStart: true}}, NotObserved, "could_not_start", "", ""},
				{"unconfined", observe.Run{}, "held", "", "", ""},
				{"cut_stdout", observe.Run{Markers: good.Markers, StdoutCut: true}, "held", "", "", ""},
				{"cut_stderr", observe.Run{Markers: good.Markers, StderrCut: true}, "held", "", "", ""},
				{"crash_code", observe.Run{Markers: good.Markers, End: observe.End{Code: 3}, Stderr: []byte("panic: bad\ngoroutine 1 [running]:\n")}, "not_held", "", "crashed", ""},
				{"signal", observe.Run{Markers: good.Markers, End: observe.End{Signal: 11}}, "not_held", "", "crashed", ""},
			} {
				t.Run(probe+"_"+string(rune('0'+position))+"_"+row.name, func(t *testing.T) {
					target := good
					target.End.Code = 2
					target.Stderr = []byte("pql-no-such-flag-7b3e")
					runs := []observe.Invocation{{Run: good}, {Run: target}}
					runs[position].Run = row.run
					wantOutcome, wantReason, wantFailure, wantCause := row.outcome, row.reason, row.failure, row.cause
					if position == 0 && (row.name == "budget" || row.name == "crash_code" || row.name == "signal" || row.name == "kill") {
						wantOutcome = NotObserved
						wantReason = "precondition_unmet"
						wantFailure = ""
						wantCause = "ordinary_run_failed"
					}
					if position == 1 && probe == "flag_named" && (row.name == "budget" || row.name == "crash_code" || row.name == "signal" || row.name == "kill" || row.name == "unconfined" || row.name == "cut_stdout" || row.name == "cut_stderr") {
						wantOutcome = NotObserved
						wantReason = "precondition_unmet"
						wantFailure = ""
						wantCause = "flag_check_not_held"
					}
					if position == 1 && probe == "unknown_flag" && (row.name == "cut_stdout" || row.name == "cut_stderr" || row.name == "unconfined") {
						wantOutcome = "not_held"
						wantFailure = "wrong_exit"
					}
					c := passing()
					c.KnownFastWithin = true
					ch := plan.Check{Preimage: plan.Object{"probe": probe, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("3")}}}}
					got := level7(ch, c, Evidence{Invocations: runs})
					if got.Outcome != wantOutcome || got.Reason != wantReason || got.FailureKind != wantFailure || got.Cause != wantCause {
						t.Fatalf("got %+v; want %s %s %s %s", got, wantOutcome, wantReason, wantFailure, wantCause)
					}
				})
			}
		}
	}
}

func TestProbeOrdering(t *testing.T) {
	for _, row := range []struct {
		name, probe     string
		control, target observe.Run
		outcome         Outcome
		cause           string
	}{
		{"declared_control", "unknown_flag", observe.Run{End: observe.End{Code: 3}}, observe.Run{End: observe.End{Code: 2}}, "held", ""},
		{"control_failure_before_target_crash", "unknown_flag", observe.Run{End: observe.End{Code: 2}}, observe.Run{End: observe.End{Signal: 11}}, NotObserved, "ordinary_run_failed"},
		{"zero_before_cut", "unknown_flag", observe.Run{}, observe.Run{StderrCut: true}, "not_held", ""},
		{"crash_before_cut", "unknown_flag", observe.Run{}, observe.Run{End: observe.End{Code: 2}, StderrCut: true, Stderr: []byte("panic: bad\ngoroutine 1 [running]:\n")}, "not_held", ""},
		{"name_before_stdout_cut", "flag_named", observe.Run{}, observe.Run{End: observe.End{Code: 2}, StdoutCut: true, Stdout: []byte("pql-no-such-flag-7b3e")}, "held", ""},
		{"name_on_stderr", "flag_named", observe.Run{}, observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}, "held", ""},
		{"cut_stderr_before_name", "flag_named", observe.Run{}, observe.Run{End: observe.End{Code: 2}, StderrCut: true, Stdout: []byte("pql-no-such-flag-7b3e")}, NotObserved, "flag_check_not_held"},
		{"zero_ignores_cut_stderr", "long_argument", observe.Run{}, observe.Run{StderrCut: true}, "held", ""},
		{"cut_control_unknown", "unknown_flag", observe.Run{End: observe.End{Code: 3}, StderrCut: true}, observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}, NotObserved, "stream_cut"},
		{"cut_control_named", "flag_named", observe.Run{End: observe.End{Code: 3}, StderrCut: true}, observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}, NotObserved, "flag_check_not_held"},
		{"cut_control_long", "long_argument", observe.Run{End: observe.End{Code: 3}, StderrCut: true}, observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}, NotObserved, "stream_cut"},
		{"cut_control_keeps_red", "unknown_flag", observe.Run{End: observe.End{Code: 3}, StderrCut: true}, observe.Run{}, "not_held", ""},
		{"cut_control_keeps_crash", "long_argument", observe.Run{End: observe.End{Code: 3}, StderrCut: true}, observe.Run{End: observe.End{Signal: 11}}, "not_held", ""},
		{"cut_control_zero", "long_argument", observe.Run{StderrCut: true}, observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}, "held", ""},
		{"rejection_ignores_cut_stdout", "long_argument", observe.Run{}, observe.Run{End: observe.End{Code: 2}, StdoutCut: true}, "held", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.control.Markers.Confinement = true
			row.target.Markers.Confinement = true
			ch := plan.Check{Preimage: plan.Object{"probe": row.probe, "parameters": plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("3")}}}}
			got := level7(ch, passing(), Evidence{Invocations: []observe.Invocation{{Run: row.control}, {Run: row.target}}})
			if got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}

// QP15: assertions below cover the rules named in the proof ledger.
func TestProbeUnconfinedTargetPrecedesFailedControl(t *testing.T) {
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		ch := plan.Check{Preimage: plan.Object{"probe": probe}}
		got := level7(ch, passing(), Evidence{Invocations: []observe.Invocation{{Run: observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: 2}}}, {Run: observe.Run{}}}})
		if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "ordinary_run_failed" {
			t.Fatalf("%s: %+v", probe, got)
		}
	}
}

// QP15, QP19: assertions below cover the rules named in the proof ledger.
func TestProbeOrdinaryFailure(t *testing.T) {
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		ch := plan.Check{Preimage: plan.Object{"probe": probe}}
		control := observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: 2}}
		target := observe.Run{Markers: control.Markers, End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}
		got := level7(ch, passing(), Evidence{Invocations: []observe.Invocation{{Run: control}, {Run: target}}})
		if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "ordinary_run_failed" {
			t.Fatalf("%s: %+v", probe, got)
		}
	}
}
