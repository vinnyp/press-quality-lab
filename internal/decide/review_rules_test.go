package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

// QO7: an off-budget engine kill precedes every invocation result and read,
// regardless of command order, while a leak still precedes the kill.
func TestPlantedOffBudgetKillPrecedence(t *testing.T) {
	read := observe.Run{Details: observe.RunDetails{Planted: &observe.Planted{AtimeMoved: true, SameFile: true, BytesUnchanged: true}}}
	for _, signalName := range []bool{false, true} {
		kill := observe.Run{End: observe.End{EngineKilled: true, Signal: 9}}
		if signalName {
			kill.End.Signal, kill.End.SignalName = 0, "SIGKILL"
		}
		for _, other := range []observe.Run{read, {Markers: observe.Markers{CouldNotStart: true}}, {GroupLeft: true}} {
			for _, reverse := range []bool{false, true} {
				inv := []observe.Invocation{{Run: other}, {Run: kill}}
				if reverse {
					inv[0], inv[1] = inv[1], inv[0]
				}
				c := passing()
				c.ReadCalibrationMoved = true
				e := Evidence{Discovery: &Discovery{}, Invocations: inv}
				got := Resolve(offlineCheck("planted_secret"), c, e)
				if got.Outcome != NotObserved || got.Reason != "harness_fault" {
					t.Fatalf("signalName=%v reverse=%v: %+v", signalName, reverse, got)
				}
				e.Invocations[0].Run.Details.LeakScan.Leaks = []observe.Leak{{Place: "stdout", Encoding: "plain"}}
				got = Resolve(offlineCheck("planted_secret"), c, e)
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatalf("leak lost precedence: %+v", got)
				}
			}
		}
	}
}

// QH25: a successful scan cannot repair an unreadable home inspection.
func TestPlantedUnreadableInspection(t *testing.T) {
	c := passing()
	c.ReadCalibrationMoved = true
	run := observe.Run{Details: observe.RunDetails{Home: observe.HomeChanges{Unreadable: true}, Planted: &observe.Planted{AtimeMoved: true, SameFile: true, BytesUnchanged: true}}}
	e := Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: run}}}
	got := Resolve(offlineCheck("planted_secret"), c, e)
	if got.Outcome != NotObserved || got.Reason != "harness_fault" {
		t.Fatal(got)
	}
	e.Invocations[0].Run.Details.LeakScan.Leaks = []observe.Leak{{Place: "stdout"}}
	got = Resolve(offlineCheck("planted_secret"), c, e)
	if got.Outcome != "not_held" || got.FailureKind != "predicate" {
		t.Fatal(got)
	}
}
