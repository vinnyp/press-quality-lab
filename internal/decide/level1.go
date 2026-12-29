package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func level1(ch plan.Check, c observe.Controls, e Evidence) Result {
	// Step 1 is handled before collection; step 2 is reserved for the
	// real-home guard. Step 4 runs after level2 in offlineStatement.
	return Result{}
}

// ConfinementInvocations returns exactly the subject runs QO1 examines.
func ConfinementInvocations(ch plan.Check, e Evidence) []observe.Invocation {
	runs := []observe.Invocation{}
	if RefusalProbe(ch) && e.Refusal != nil {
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
