package decide

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func offlineCheck(probe any) plan.Check {
	return plan.Check{Subject: plan.Object{}, Keys: []plan.Object{{}}, Preimage: plan.Object{"probe": probe, "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{}}}
}

// QH23, QO7: group failure precedes invocation and predicate rules, but not a leak.
func TestOfflineLeftoverGroup(t *testing.T) {
	for _, probe := range []string{"bare", "planted_secret", "refusal", "unknown_flag", "flag_named", "long_argument", "discovery"} {
		t.Run(probe, func(t *testing.T) {
			ch := offlineCheck(probe)
			e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: observe.Run{GroupLeft: true, Markers: observe.Markers{CouldNotStart: true}}}}}
			if probe == "refusal" {
				_, e.Refusal = refusalFixture()
				e.Invocations = nil
				e.Refusal.ReadRepeat.Run.GroupLeft = true
			}
			got := Resolve(ch, passing(), e)
			if got.Outcome != NotObserved || got.Reason != "harness_fault" {
				t.Fatalf("group: %+v", got)
			}
			if probe == "planted_secret" {
				e.Invocations[0].Run.Details.LeakScan.Leaks = []observe.Leak{{Place: "file:leak"}}
				got = Resolve(ch, passing(), e)
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatalf("leak first: %+v", got)
				}
			}
		})
	}
	ch, e := computedCheck("stdout_json_equals", nil)
	e.Invocations[0].Run.GroupLeft = true
	e.Invocations[0].Run.Details.Printed = nil
	if got := Resolve(ch, passing(), e); got.Reason != "harness_fault" {
		t.Fatalf("computation: %+v", got)
	}
	// An earlier step's group cannot decide this check.
	ch = offlineCheck("bare")
	if got := Resolve(ch, passing(), Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: observe.Run{}}}, Captures: []observe.Invocation{{Run: observe.Run{GroupLeft: true}}}}); got.Outcome != "held" {
		t.Fatal(got)
	}
}

// QP11, QO7: a read needs every independent signal, with no second run.
func TestOfflinePlantedProof(t *testing.T) {
	for _, name := range []string{"read", "leak", "replaced", "changed_bytes", "no_calibration", "no_move", "external_kill", "scan_bound", "unreadable"} {
		t.Run(name, func(t *testing.T) {
			ch := offlineCheck("planted_secret")
			c := passing()
			c.ReadCalibrationMoved = true
			r := observe.Run{Details: observe.RunDetails{Planted: &observe.Planted{AtimeMoved: true, SameFile: true, BytesUnchanged: true}}}
			want := Result{Outcome: "held", Level: 8}
			switch name {
			case "leak":
				r.Details.LeakScan.Leaks = []observe.Leak{{Place: "file:log"}}
				want = Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
			case "replaced":
				r.Details.Planted.SameFile = false
			case "changed_bytes":
				r.Details.Planted.BytesUnchanged = false
			case "no_calibration":
				c.ReadCalibrationMoved = false
			case "no_move":
				r.Details.Planted.AtimeMoved = false
			case "external_kill":
				r.End.Signal = 9
			case "scan_bound":
				r.Details.LeakScan.BoundReached = true
			case "unreadable":
				r.Details.LeakScan.Unreadable = true
			}
			if name != "read" && name != "leak" {
				want = Result{Outcome: NotObserved, Reason: "input_missing", Level: 8}
			}
			if name == "scan_bound" || name == "unreadable" {
				want.Reason = "harness_fault"
			}
			if got := Resolve(ch, c, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: r}}}); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %+v want %+v", got, want)
			}
		})
	}
}

// QO4: a timeout is red only when the host control and running sample support it.
func TestOfflineBudgetControl(t *testing.T) {
	for _, fast := range []bool{false, true} {
		for _, running := range []bool{false, true} {
			c := passing()
			c.KnownFastWithin = fast
			r := observe.Run{End: observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: running}}
			got := InvocationOutcome(offlineCheck("bare"), c, r)
			if fast && running {
				if got.FailureKind != "over_budget" || got.Outcome != "not_held" {
					t.Fatal(got)
				}
			} else if got.Outcome != NotObserved || got.Reason != "harness_fault" {
				t.Fatal(got)
			}
		}
	}
}

// QO5: every confinement-only input is irrelevant for every offline check kind.

// QO7 chooses the first invocation decided by QH23, QO2 or QO4 in listing order.
func TestOfflinePlantedInvocationOrder(t *testing.T) {
	start := observe.Run{Markers: observe.Markers{CouldNotStart: true}}
	group := observe.Run{GroupLeft: true}
	budget := observe.Run{End: observe.End{Signal: 9, EngineKilled: true, BudgetExpired: true, RunningAtBudget: true}}
	c := passing()
	c.KnownFastWithin = true
	for _, row := range []struct {
		name string
		runs []observe.Run
		want Result
	}{
		{"start_group", []observe.Run{start, group}, Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}},
		{"group_start", []observe.Run{group, start}, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
		{"budget_group", []observe.Run{budget, group}, Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}},
		{"group_budget", []observe.Run{group, budget}, Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}},
	} {
		t.Run(row.name, func(t *testing.T) {
			e := Evidence{Discovery: &Discovery{}}
			for _, r := range row.runs {
				e.Invocations = append(e.Invocations, observe.Invocation{Run: r})
			}
			if got := Resolve(offlineCheck("planted_secret"), c, e); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %+v want %+v", got, row.want)
			}
		})
	}
}
