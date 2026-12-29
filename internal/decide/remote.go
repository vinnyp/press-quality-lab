package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// offlineStatement is step 4, after QS5 and before QD4 and QA7.
func offlineStatement(ch plan.Check, _ observe.Controls, _ Evidence) Result {
	if ch.Remote.LeftOut {
		return Result{Level: 2, Fault: &plan.Fault{Rule: "QO8", Cause: "left-out check must not be resolved"}}
	}
	if ch.Remote.Unstated {
		return Result{Level: 2, Outcome: NotObserved, Reason: "input_missing", Cause: "remote_effect_unstated"}
	}
	return Result{}
}
