package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func level1(ch plan.Check, c observe.Controls, e Evidence) Result {
	// QO1, QH2, QH6, QH9; E-15 includes checks with no invocation.
	failed := !c.GatePassed()
	for _, invocation := range ConfinementInvocations(ch, e) {
		if !invocation.Run.Markers.Confinement {
			failed = true
		}
	}
	if failed {
		return Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Level: 1}
	}
	return Result{}
}

// ConfinementInvocations returns exactly the subject runs QO1 examines.
func ConfinementInvocations(ch plan.Check, e Evidence) []observe.Invocation {
	runs := []observe.Invocation{}
	if !ch.Mode.IsLive() && ch.Preimage["probe"] == "refusal" && e.Refusal != nil {
		for _, inv := range refusalRuns(e.Refusal) {
			if inv != nil && !inv.Run.CopyChanged {
				runs = append(runs, *inv)
			}
		}
	}
	for _, inv := range e.Invocations {
		if inv.Key["computation"] == nil && !inv.Run.CopyChanged {
			runs = append(runs, inv)
		}
	}
	for _, comp := range Computations(ch) {
		for _, name := range array(comp["captures"]) {
			for _, inv := range e.Captures {
				if inv.Key["runbook"] == ch.Preimage["runbook"] && inv.Key["step"] == name && !inv.Run.CopyChanged {
					runs = append(runs, inv)
				}
			}
		}
	}
	return runs
}
