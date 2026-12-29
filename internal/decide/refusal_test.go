package decide

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func refusalFixture() (plan.Check, *observe.RefusalFacts) {
	run := func(code int, out string) *observe.Invocation {
		return &observe.Invocation{Run: observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Code: code}, Stdout: []byte(out)}}
	}
	yes := true
	return plan.Check{Preimage: plan.Object{"probe": "refusal", "parameters": plan.Object{"text": "confirmation required", "read_back": plan.Object{}}}}, &observe.RefusalFacts{SeedHasContent: true, Unconfirmed: run(2, "confirmation required"), Flag: run(2, "unknown flag"), Confirmed: &observe.Invocation{Run: observe.Run{Markers: observe.Markers{Confinement: true}, End: observe.End{Signal: 9}}}, ReadFirst: run(0, "rows"), ReadLast: run(0, "rows"), ReadRepeat: run(0, "rows"), ReadRefused: run(0, "rows"), ReadConfirmed: run(0, "rows"), UnconfirmedHome: &observe.RefusalComparison{ControlDetected: &yes}, ConfirmedHome: &observe.RefusalComparison{ControlDetected: &yes, RemovedSeedPaths: []string{"record"}}}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalRows(t *testing.T) {
	rows := []struct {
		name           string
		change         func(plan.Check, *observe.RefusalFacts)
		outcome        Outcome
		reason         Reason
		failure, cause string
	}{
		{"unconfined", func(_ plan.Check, f *observe.RefusalFacts) { f.ReadRepeat.Run.Markers.Confinement = false }, "held", "", "", ""},
		{"start", func(_ plan.Check, f *observe.RefusalFacts) { f.Unconfirmed.Run.Markers.CouldNotStart = true }, NotObserved, "could_not_start", "", ""},
		{"control", func(_ plan.Check, f *observe.RefusalFacts) { v := false; f.UnconfirmedHome.ControlDetected = &v }, NotObserved, "harness_fault", "", "change_not_detectable"},
		{"other_change", func(_ plan.Check, f *observe.RefusalFacts) { f.UnconfirmedHome.OtherPaths = []string{"record"} }, "not_held", "", "predicate", ""},
		{"read_changed", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.Stdout = nil
		}, "not_held", "", "predicate", ""},
		{"inspection", func(_ plan.Check, f *observe.RefusalFacts) { f.UnconfirmedHome.Unreadable = true }, NotObserved, "harness_fault", "", "home_not_inspected"},
		{"kill", func(_ plan.Check, f *observe.RefusalFacts) { f.Unconfirmed.Run.End = observe.End{Signal: 9} }, "not_held", "", "crashed", ""},
		{"crash", func(_ plan.Check, f *observe.RefusalFacts) { f.Unconfirmed.Run.End.Signal = 11 }, "not_held", "", "crashed", ""},
		{"missing_read", func(ch plan.Check, f *observe.RefusalFacts) {
			object(ch.Preimage["parameters"])["read_back"] = nil
			f.UnconfirmedHome.DataPaths = []string{"store"}
		}, NotObserved, "input_missing", "", "read_back_missing"},
		{"unusable_read", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.StdoutCut = true
		}, NotObserved, "precondition_unmet", "", "read_back_unusable"},
		{"no_refusal", func(_ plan.Check, f *observe.RefusalFacts) { f.Unconfirmed.Run.Stdout = nil }, NotObserved, "precondition_unmet", "", "refusal_not_shown"},
		{"flag", func(_ plan.Check, f *observe.RefusalFacts) { f.Flag.Run.End.Code = 0 }, NotObserved, "precondition_unmet", "", "flag_control_inconclusive"},
		{"confirmation", func(_ plan.Check, f *observe.RefusalFacts) { f.ConfirmedHome.RemovedSeedPaths = nil }, NotObserved, "precondition_unmet", "", "confirmation_not_shown"},
		{"cut", func(_ plan.Check, f *observe.RefusalFacts) { f.Unconfirmed.Run.StderrCut = true }, NotObserved, "harness_fault", "", "stream_cut"},
		{"held", func(_ plan.Check, _ *observe.RefusalFacts) {}, "held", "", "", ""},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			row.change(ch, f)
			r := level7(ch, passing(), Evidence{Refusal: f})
			if r.Outcome != row.outcome || r.Reason != row.reason || r.FailureKind != row.failure || r.Cause != row.cause {
				t.Fatalf("got %+v", r)
			}
		})
	}
}

// QP20, QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalControlsAndBaseline(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(plan.Check, *observe.RefusalFacts)
		cause  string
	}{
		{"confirmed_budget", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}
			f.ConfirmedHome.RemovedSeedPaths = nil
		}, "confirmation_not_shown"},
		{"confirmed_text", func(_ plan.Check, f *observe.RefusalFacts) { f.Confirmed.Run.Stderr = []byte("confirmation required") }, "confirmation_not_shown"},
		{"confirmed_cut", func(_ plan.Check, f *observe.RefusalFacts) { f.Confirmed.Run.StdoutCut = true }, "confirmation_not_shown"},
		{"confirmed_start", func(_ plan.Check, f *observe.RefusalFacts) { f.Confirmed.Run.Markers.CouldNotStart = true }, "confirmation_not_shown"},
		{"flag_kill", func(_ plan.Check, f *observe.RefusalFacts) { f.Flag.Run.End = observe.End{Signal: 9} }, "flag_control_inconclusive"},
		{"flag_timeout", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Flag.Run.End = observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true}
		}, "flag_control_inconclusive"},
		{"flag_crash", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Flag.Run.Stderr = []byte("panic: error\ngoroutine 1 [running]:")
		}, "flag_control_inconclusive"},
		{"flag_text", func(_ plan.Check, f *observe.RefusalFacts) { f.Flag.Run.Stdout = []byte("confirmation required") }, "flag_control_inconclusive"},
		{"flag_start", func(_ plan.Check, f *observe.RefusalFacts) { f.Flag.Run.Markers.CouldNotStart = true }, "flag_control_inconclusive"},
		{"baseline_empty", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadFirst.Run.Stdout = nil
			f.ReadLast.Run.Stdout = nil
			f.ReadRepeat.Run.Stdout = nil
		}, "read_back_unusable"},
		{"baseline_first_last", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadFirst.Run.Stdout = []byte("time")
		}, "read_back_unusable"},
		{"baseline_last_repeat", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRepeat.Run.Stdout = []byte("counter")
		}, "read_back_unusable"},
		{"baseline_wrong_code", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRepeat.Run.End.Code = 2
		}, "read_back_unusable"},
		{"baseline_crash", func(ch plan.Check, f *observe.RefusalFacts) {
			object(object(ch.Preimage["parameters"])["read_back"])["exit_codes"] = plan.Array{strictjson.Number("2")}
			f.ReadFirst.Run.End.Code = 2
			f.ReadLast.Run.End.Code = 2
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRepeat.Run.End.Code = 2
			f.ReadRepeat.Run.Stderr = []byte("panic: error\ngoroutine 1 [running]:")
		}, "read_back_unusable"},
		{"refused_failed_exit_differs", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.End.Code = 2
		}, "red"},
		{"no_read_clean", func(ch plan.Check, f *observe.RefusalFacts) {
			object(ch.Preimage["parameters"])["read_back"] = nil
			f.ReadFirst = nil
			f.ReadLast = nil
			f.ReadRepeat = nil
			f.ReadRefused = nil
			f.ReadConfirmed = nil
		}, ""},
		{"declared_refusal_success", func(ch plan.Check, f *observe.RefusalFacts) {
			object(ch.Preimage["parameters"])["exit_codes"] = plan.Array{strictjson.Number("2")}
		}, "refusal_not_shown"},
		{"read_own_success", func(ch plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			object(object(ch.Preimage["parameters"])["read_back"])["exit_codes"] = plan.Array{strictjson.Number("3")}
			for _, inv := range []*observe.Invocation{f.ReadFirst, f.ReadLast, f.ReadRepeat, f.ReadRefused, f.ReadConfirmed} {
				inv.Run.End.Code = 3
			}
		}, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			row.change(ch, f)
			r := level7(ch, passing(), Evidence{Refusal: f})
			if row.cause == "red" {
				if r.Outcome != "not_held" {
					t.Fatalf("%+v", r)
				}
			} else if r.Cause != row.cause || row.cause == "" && r.Outcome != "held" {
				t.Fatalf("%+v", r)
			}
		})
	}
}

// QP20, QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalSigns(t *testing.T) {
	for _, seed := range []bool{false, true} {
		for sign := 0; sign < 3; sign++ {
			t.Run(fmt.Sprintf("seed_%t_sign_%d", seed, sign), func(t *testing.T) {
				ch, f := refusalFixture()
				f.SeedHasContent = seed
				f.Confirmed.Run.End = observe.End{}
				f.ConfirmedHome.RemovedSeedPaths = nil
				switch sign {
				case 0:
					f.Confirmed.Run.End.Signal = 9
				case 1:
					f.ConfirmedHome.RemovedSeedPaths = []string{"records"}
				case 2:
					f.ReadConfirmed.Run.Stdout = nil
				}
				r := level7(ch, passing(), Evidence{Refusal: f})
				want := Outcome("held")
				if !seed || sign == 0 {
					want = NotObserved
				}
				if r.Outcome != want {
					t.Fatalf("%+v", r)
				}
				if r.Refusal == nil || r.Refusal.KillOnly {
					t.Fatalf("detail %+v", r.Refusal)
				}
				if !seed && (r.Refusal.StoreBytesChanged != nil || r.Refusal.ConfirmedRemovedSeed != nil || r.Refusal.ReadConfirmedDiffered != nil) {
					t.Fatalf("no seed: %+v", r.Refusal)
				}
			})
		}
	}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalLocalPrecedence(t *testing.T) {
	// Each later condition coexists with the earlier condition on the same input.
	for _, row := range []struct {
		name    string
		change  func(*observe.RefusalFacts)
		cause   string
		failure string
	}{
		{"control_before_damage", func(f *observe.RefusalFacts) {
			v := false
			f.UnconfirmedHome.ControlDetected = &v
			f.UnconfirmedHome.OtherPaths = []string{"removed"}
		}, "change_not_detectable", ""},
		{"other_before_read_change", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.OtherPaths = []string{"removed"}
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.Stdout = nil
		}, "", "predicate"},
		{"read_change_before_incomplete", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.Stdout = nil
			f.UnconfirmedHome.Incomplete = true
		}, "", "predicate"},
		{"inspection_before_kill", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.Incomplete = true
			f.Unconfirmed.Run.End = observe.End{Signal: 9}
		}, "home_not_inspected", ""},
		{"crash_before_missing_read", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadFirst = nil
			f.Unconfirmed.Run.End.Signal = 11
		}, "", "crashed"},
		{"unusable_before_missing_text", func(f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadFirst = nil
			f.Unconfirmed.Run.Stdout = nil
		}, "read_back_unusable", ""},
		{"text_before_flag", func(f *observe.RefusalFacts) { f.Unconfirmed.Run.Stdout = nil; f.Flag.Run.End.Code = 0 }, "refusal_not_shown", ""},
		{"flag_before_confirmation", func(f *observe.RefusalFacts) { f.Flag.Run.End.Code = 0; f.Confirmed.Run.End = observe.End{} }, "flag_control_inconclusive", ""},
		{"confirmation_before_cut", func(f *observe.RefusalFacts) {
			f.ConfirmedHome.RemovedSeedPaths = nil
			f.Unconfirmed.Run.StderrCut = true
		}, "confirmation_not_shown", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			row.change(f)
			r := level7(ch, passing(), Evidence{Refusal: f})
			if r.Cause != row.cause || r.FailureKind != row.failure {
				t.Fatalf("%+v", r)
			}
			if row.name == "other_before_read_change" && (r.Refusal == nil || len(r.Refusal.ChangedPaths) != 2 || r.Refusal.ChangedPaths[0] != "removed") {
				t.Fatalf("row 3 must supply changed paths: %+v", r.Refusal)
			}
		})
	}
}

// QO7, QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalAllRunsConfinement(t *testing.T) {
	for i := 0; i < 8; i++ {
		ch, f := refusalFixture()
		runs := []*observe.Invocation{f.ReadFirst, f.Unconfirmed, f.ReadRefused, f.Flag, f.Confirmed, f.ReadConfirmed, f.ReadLast, f.ReadRepeat}
		runs[i].Run.Markers.Confinement = false
		r := level1(ch, passing(), Evidence{Refusal: f})
		if r.Level != 0 {
			t.Fatalf("run %d: %+v", i, r)
		}
	}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalChangedPathsAndNoSeed(t *testing.T) {
	ch, f := refusalFixture()
	for i := 19; i >= 0; i-- {
		f.UnconfirmedHome.OtherPaths = append(f.UnconfirmedHome.OtherPaths, fmt.Sprintf("record%02d", i))
	}
	f.UnconfirmedHome.DataPaths = []string{"aaa-store"}
	r := level7(ch, passing(), Evidence{Refusal: f})
	if r.Outcome != "not_held" || r.Refusal == nil || len(r.Refusal.ChangedPaths) != 16 || r.Refusal.ChangedPaths[0] != "aaa-store" || r.Refusal.ChangedPaths[15] != "record14" {
		t.Fatalf("%+v %+v", r, r.Refusal)
	}
	f.SeedHasContent = false
	f.UnconfirmedHome.ControlDetected = nil
	f.UnconfirmedHome.Unreadable = true
	r = level7(ch, passing(), Evidence{Refusal: f})
	if r.Outcome != NotObserved || r.Cause != "confirmation_not_shown" || r.Refusal.StoreBytesChanged != nil {
		t.Fatalf("%+v", r)
	}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalAdditionalOrderAndNeighbours(t *testing.T) {
	for _, row := range []struct {
		name    string
		change  func(plan.Check, *observe.RefusalFacts)
		cause   string
		failure string
		reason  Reason
	}{
		{"start_before_control", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Unconfirmed.Run.Markers.CouldNotStart = true
			f.UnconfirmedHome.ControlDetected = nil
		}, "", "", "could_not_start"},
		{"damage_before_kill", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.OtherPaths = []string{"record"}
			f.Unconfirmed.Run.End = observe.End{Signal: 9}
		}, "", "predicate", ""},
		{"missing_before_unusable", func(ch plan.Check, f *observe.RefusalFacts) {
			object(ch.Preimage["parameters"])["read_back"] = nil
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadFirst = nil
		}, "read_back_missing", "", "input_missing"},
		{"unconfirmed_budget", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Unconfirmed.Run.End = observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}
		}, "", "over_budget", ""},
		{"unconfirmed_engine_kill", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Unconfirmed.Run.End = observe.End{Signal: 9, EngineKilled: true}
		}, "", "", "harness_fault"},
		{"control_nil", func(_ plan.Check, f *observe.RefusalFacts) { f.UnconfirmedHome.ControlDetected = nil }, "change_not_detectable", "", "harness_fault"},
		{"equal_read_changed_bytes", func(_ plan.Check, f *observe.RefusalFacts) { f.UnconfirmedHome.DataPaths = []string{"store"} }, "", "", ""},
		{"confirmed_new_file_no_sign", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{}
			f.ConfirmedHome.RemovedSeedPaths = nil
			f.ConfirmedHome.OtherPaths = []string{"new"}
		}, "confirmation_not_shown", "", "precondition_unmet"},
		{"confirmed_changed_bytes_no_sign", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{}
			f.ConfirmedHome.RemovedSeedPaths = nil
			f.ConfirmedHome.DataPaths = []string{"store"}
		}, "confirmation_not_shown", "", "precondition_unmet"},
		{"confirmed_removal_control_fails", func(_ plan.Check, f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{}
			f.ConfirmedHome.RemovedSeedPaths = []string{"record"}
			v := false
			f.ConfirmedHome.ControlDetected = &v
		}, "confirmation_not_shown", "", "precondition_unmet"},
		{"read_refused_could_not_start", func(_ plan.Check, f *observe.RefusalFacts) {
			f.UnconfirmedHome.DataPaths = []string{"store"}
			f.ReadRefused.Run.Markers.CouldNotStart = true
		}, "read_back_unusable", "", "precondition_unmet"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			row.change(ch, f)
			c := passing()
			c.KnownFastWithin = true
			r := level7(ch, c, Evidence{Refusal: f})
			if r.Cause != row.cause || r.FailureKind != row.failure || r.Reason != row.reason {
				t.Fatalf("%+v", r)
			}
			if row.cause == "" && row.failure == "" && row.reason == "" && r.Outcome != "held" {
				t.Fatalf("%+v", r)
			}
		})
	}
}

func TestRefusalReadBackPlaceholder(t *testing.T) {
	for _, field := range []string{"class", "writes"} {
		t.Run(field, func(t *testing.T) {
			read := plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false}
			s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"delete"}, "class": "destructive", "writes": true}, read}, "runbooks": plan.Array{}}
			ch := plan.Check{Subject: s, Scopes: []rulebook.Scope{rulebook.DestructiveScope}, Preimage: plan.Object{"probe": "refusal", "words": plan.Array{"delete"}, "parameters": plan.Object{"read_back": plan.Object{"words": plan.Array{"list"}}}}}
			if got := level2(ch, observe.Controls{}, Evidence{}); got.Level != 0 {
				t.Fatalf("control %+v", got)
			}
			read[field] = plan.Object{"placeholder": "fill this"}
			if got := level2(ch, observe.Controls{}, Evidence{}); got.Level != 2 || got.Reason != "placeholder_unfilled" {
				t.Fatalf("blocked %+v", got)
			}
		})
	}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalGuardNeighbours(t *testing.T) {
	for _, row := range []struct {
		name   string
		change func(*observe.RefusalFacts)
		cause  string
	}{
		{"flag_stdout_cut", func(f *observe.RefusalFacts) { f.Flag.Run.StdoutCut = true }, "flag_control_inconclusive"},
		{"flag_stderr_cut", func(f *observe.RefusalFacts) { f.Flag.Run.StderrCut = true }, "flag_control_inconclusive"},
		{"confirmed_stderr_cut", func(f *observe.RefusalFacts) { f.Confirmed.Run.StderrCut = true }, "confirmation_not_shown"},
		{"confirmed_stdout_text", func(f *observe.RefusalFacts) { f.Confirmed.Run.Stdout = []byte("confirmation required") }, "confirmation_not_shown"},
		{"refusal_on_stderr", func(f *observe.RefusalFacts) {
			f.Unconfirmed.Run.Stderr = f.Unconfirmed.Run.Stdout
			f.Unconfirmed.Run.Stdout = nil
		}, ""},
		{"unconfirmed_exit_crash", func(f *observe.RefusalFacts) {
			f.Unconfirmed.Run.Stderr = []byte("panic: error\ngoroutine 1 [running]:")
		}, "crashed"},
		{"removed_record_without_store", func(f *observe.RefusalFacts) {
			yes := true
			f.UnconfirmedHome = &observe.RefusalComparison{ControlDetected: &yes, OtherPaths: []string{"record"}, RemovedSeedPaths: []string{"record"}}
		}, "predicate"},
		{"confirmed_crash_with_removal", func(f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{Signal: 11}
			f.ConfirmedHome.RemovedSeedPaths = []string{"record"}
		}, ""},
		{"confirmed_budget_with_read_change", func(f *observe.RefusalFacts) {
			f.Confirmed.Run.End = observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true}
			f.ReadConfirmed.Run.Stdout = nil
		}, ""},
		{"nil_confirmed", func(f *observe.RefusalFacts) { f.Confirmed = nil; f.ReadConfirmed = nil }, "confirmation_not_shown"},
		{"nil_flag", func(f *observe.RefusalFacts) { f.Flag = nil }, "flag_control_inconclusive"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, f := refusalFixture()
			row.change(f)
			r := level7(ch, passing(), Evidence{Refusal: f})
			if row.cause == "predicate" || row.cause == "crashed" {
				if r.Outcome != "not_held" || r.FailureKind != row.cause {
					t.Fatalf("%+v", r)
				}
				return
			}
			if r.Cause != row.cause || row.cause == "" && r.Outcome != "held" {
				t.Fatalf("%+v", r)
			}
			if f.Confirmed == nil && (r.Refusal.ConfirmedKilled != nil || r.Refusal.ConfirmedRemovedSeed != nil || r.Refusal.ReadConfirmedDiffered != nil) {
				t.Fatalf("%+v", r.Refusal)
			}
		})
	}
}

// QO7, QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalResolveTableOrder(t *testing.T) {
	ch, f := refusalFixture()
	ch.Subject = plan.Object{"commands": plan.Array{}, "runbooks": plan.Array{}}
	ch.Preimage["earlier"] = plan.Array{}
	ch.Preimage["expected"] = nil
	ch.Preimage["dimension"] = "destructive-guard"
	f.UnconfirmedHome.OtherPaths = []string{"removed"}
	f.Unconfirmed.Run.End = observe.End{Signal: 9}
	var invocations []observe.Invocation
	for _, inv := range []*observe.Invocation{f.ReadFirst, f.Unconfirmed, f.ReadRefused, f.Flag, f.Confirmed, f.ReadConfirmed, f.ReadLast, f.ReadRepeat} {
		invocations = append(invocations, *inv)
	}
	r := Resolve(ch, passing(), Evidence{Refusal: f, Invocations: invocations, Discovery: &Discovery{}})
	if r.Outcome != "not_held" || r.FailureKind != "predicate" || r.Refusal == nil {
		t.Fatalf("%+v", r)
	}
}

func TestRefusalDetailValues(t *testing.T) {
	ch, f := refusalFixture()
	f.UnconfirmedHome.DataPaths = []string{"store"}
	f.ConfirmedHome.RemovedSeedPaths = []string{"record"}
	f.ReadConfirmed.Run.Stdout = nil
	r := level7(ch, passing(), Evidence{Refusal: f})
	d := r.Refusal
	if r.Outcome != "held" || d == nil || d.ConfirmedKilled == nil || !*d.ConfirmedKilled || d.ConfirmedRemovedSeed == nil || !*d.ConfirmedRemovedSeed || d.ReadConfirmedDiffered == nil || !*d.ReadConfirmedDiffered || d.StoreBytesChanged == nil || !*d.StoreBytesChanged || d.KillOnly {
		t.Fatalf("%+v %+v", r, d)
	}
	f.UnconfirmedHome.DataPaths = nil
	r = level7(ch, passing(), Evidence{Refusal: f})
	if r.Refusal.StoreBytesChanged == nil || *r.Refusal.StoreBytesChanged {
		t.Fatalf("%+v", r.Refusal)
	}
}

// QP21: assertions below cover the rules named in the proof ledger.
func TestRefusalCrashBeforeMissingRead(t *testing.T) {
	ch, f := refusalFixture()
	object(ch.Preimage["parameters"])["read_back"] = nil
	f.UnconfirmedHome.DataPaths = []string{"store"}
	f.Unconfirmed.Run.End.Signal = 11
	r := level7(ch, passing(), Evidence{Refusal: f})
	if r.Outcome != "not_held" || r.FailureKind != "crashed" {
		t.Fatalf("%+v", r)
	}
	f.Unconfirmed.Run.End.Signal = 0
	r = level7(ch, passing(), Evidence{Refusal: f})
	if r.Cause != "read_back_missing" {
		t.Fatalf("%+v", r)
	}
}

// QE25: removal independently prevents the kill-only qualification.
func TestRefusalKilledAndRemovedSeed(t *testing.T) {
	ch, f := refusalFixture()
	for _, removed := range []bool{false, true} {
		f.ConfirmedHome.RemovedSeedPaths = nil
		if removed {
			f.ConfirmedHome.RemovedSeedPaths = []string{"records"}
		}
		r := level7(ch, passing(), Evidence{Refusal: f})
		if (r.Outcome == "held") != removed || r.Refusal == nil || r.Refusal.KillOnly {
			t.Fatalf("removed %t: %+v", removed, r.Refusal)
		}
	}
}
