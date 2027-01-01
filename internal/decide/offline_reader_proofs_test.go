package decide

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QO7, QP15: preserve the offline reader's argument assertions with stated
// observations. The ordinary control is decided before the target.
func TestArgumentDecisionObservations(t *testing.T) {
	start := observe.Run{Markers: observe.Markers{CouldNotStart: true}}
	budget := observe.Run{End: observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}}
	engine := observe.Run{End: observe.End{Signal: 9, EngineKilled: true}}
	crash := observe.Run{End: observe.End{Signal: 11}}
	good := observe.Run{}
	rejected := observe.Run{End: observe.End{Code: 2}, Stderr: []byte("pql-no-such-flag-7b3e")}
	for _, probe := range []string{"unknown_flag", "flag_named", "long_argument"} {
		for _, row := range []struct {
			name             string
			ordinary, target observe.Run
			fast             bool
			want             Result
		}{
			{"held", good, rejected, true, Result{Outcome: "held", Level: 7}},
			{"ordinary_start", start, budget, true, Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}},
			{"ordinary_timeout", budget, start, true, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "ordinary_run_failed", Level: 7}},
			{"ordinary_slow_host", budget, start, false, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
			{"ordinary_engine", engine, start, true, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
			{"ordinary_crash", crash, start, true, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "ordinary_run_failed", Level: 7}},
			{"ordinary_exit", rejected, start, true, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "ordinary_run_failed", Level: 7}},
			{"target_start", good, start, true, Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}},
			{"target_engine", good, engine, true, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
			{"target_timeout", good, budget, true, Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}},
		} {
			t.Run(probe+"_"+row.name, func(t *testing.T) {
				ch := offlineCheck(probe)
				ch.Keys = []plan.Object{{"words": plan.Array{"read"}}, {"words": plan.Array{"read", "bad"}}}
				c := passing()
				c.KnownFastWithin = row.fast
				e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Key: ch.Keys[0], Run: row.ordinary}, {Key: ch.Keys[1], Run: row.target}}}
				want := row.want
				if probe == "flag_named" && row.name == "target_timeout" {
					want = Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "flag_check_not_held", Level: 7}
				}
				if got := Resolve(ch, c, e); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %+v want %+v", got, want)
				}
			})
		}
	}
}

// QO2, QO4, QO5: the old attribution assertion now checks the active offline
// path. System kills are crashes; only engine-sent kills may be timeouts.
func TestInvocationAttributionObservations(t *testing.T) {
	for _, row := range []struct {
		name        string
		run         observe.Run
		attribution observe.Attribution
		want        Result
	}{
		{"exit", observe.Run{}, observe.Exited, Result{}},
		{"exit_nonzero", observe.Run{End: observe.End{Code: 4}}, observe.Exited, Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}},
		{"start", observe.Run{Markers: observe.Markers{CouldNotStart: true}}, observe.CouldNotStart, Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}},
		{"budget", observe.Run{End: observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}}, observe.BudgetKill, Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}},
		{"engine", observe.Run{End: observe.End{Signal: 9, EngineKilled: true}}, observe.EngineKill, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
		{"memory", observe.Run{End: observe.End{Signal: 9, MemoryKilled: true}}, observe.Crashed, Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}},
		{"code_signing", observe.Run{End: observe.End{Signal: 9, CodeSigningKilled: true}}, observe.Crashed, Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}},
		{"signal", observe.Run{End: observe.End{Signal: 11}}, observe.Crashed, Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}},
		{"external_kill", observe.Run{End: observe.End{Signal: 9}}, observe.Crashed, Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := observe.OfflineAttribute(row.run)
			if err != nil || got != row.attribution {
				t.Fatalf("attribution %v %v want %v", got, err, row.attribution)
			}
			c := passing()
			c.KnownFastWithin = true
			if got := InvocationOutcome(offlineCheck("bare"), c, row.run); got != row.want {
				t.Fatalf("got %+v want %+v", got, row.want)
			}
		})
	}
}

// QP9: a store comparison cannot credit without its detected control. The
// collector's TestStoreControlPassed proves where that raw fact comes from.
func TestProbeControlFacts(t *testing.T) {
	yes, no := true, false
	for _, control := range []*bool{nil, &yes, &no} {
		ch := offlineCheck("store_unchanged")
		ch.Preimage["store"] = "data"
		ch.Seed = []plan.Entry{{Path: "data", Data: []byte("seed")}}
		e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: observe.Run{Details: observe.RunDetails{Home: observe.HomeChanges{ControlDetected: control}}}}}}
		want := Result{Outcome: "held", Level: 8}
		if control == nil || !*control {
			want = Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
		}
		if got := Resolve(ch, passing(), e); !reflect.DeepEqual(got, want) {
			t.Fatalf("control=%v got %+v want %+v", control, got, want)
		}
	}
}
