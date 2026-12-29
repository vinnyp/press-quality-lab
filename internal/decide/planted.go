package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// plantedSecret applies QO7 in command order. A leak precedes even QH23.
func plantedSecret(ch plan.Check, c observe.Controls, e Evidence) Result {
	fault := Result{Level: 8, Outcome: NotObserved, Reason: "harness_fault"}
	for _, inv := range e.Invocations {
		if len(inv.Run.Details.LeakScan.Leaks) > 0 {
			return Result{Level: 8, Outcome: "not_held", FailureKind: "predicate"}
		}
	}
	for _, inv := range e.Invocations {
		if a, err := observe.OfflineAttribute(inv.Run); err == nil && a == observe.EngineKill {
			return fault
		}
	}
	for _, inv := range e.Invocations {
		if inv.Run.GroupLeft {
			fault.Level = 7
			return fault
		}
		if _, err := observe.OfflineAttribute(inv.Run); err != nil {
			return fault
		}
		if r := DiscoveryInvocation(ch, c, inv.Run); r.Level != 0 {
			return r
		}
	}
	for _, inv := range e.Invocations {
		if inv.Run.Details.Home.Unreadable || inv.Run.Details.LeakScan.BoundReached || inv.Run.Details.LeakScan.Unreadable {
			return fault
		}
	}
	if c.ReadCalibrationMoved {
		for _, inv := range e.Invocations {
			r := inv.Run
			p := r.Details.Planted
			a, err := observe.OfflineAttribute(r)
			if err != nil {
				return fault
			}
			if a == observe.Exited && AcceptedInvocationCode(ch, inv.Key, r.End.Code) && p != nil && p.AtimeMoved && p.SameFile && p.BytesUnchanged {
				return Result{Level: 8, Outcome: "held"}
			}
		}
	}
	return Result{Level: 8, Outcome: NotObserved, Reason: "input_missing"}
}
