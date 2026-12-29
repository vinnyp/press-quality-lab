package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func level3(ch plan.Check, c observe.Controls, e Evidence) Result {
	if !ch.Mode.IsLive() {
		if r := offlineStatement(ch, c, e); r.Level != 0 {
			return r
		}
	}
	_, known := ch.Preimage["probe"]
	if !known {
		panic("QE2: preimage lacks probe")
	}
	if ch.Preimage["probe"] != nil || ch.Mode.IsLive() && ch.Preimage["family"] != nil {
		if e.Discovery == nil {
			panic(&plan.Fault{Rule: "QD4", Cause: "generated check lacks discovery facts"})
		}
		d := e.Discovery
		// QO1 blocks QD4, but this is a level-3 precondition query, not an
		// invocation reaching level 7. Other checks still serve their own keys.
		for _, invocation := range d.Invocations {
			if invocation.Run.CopyChanged {
				return Result{}
			}
		}
		if !(ch.Mode.IsLive() && d.hasDiscoveryRequest()) && d.Ran && !d.RequestBound && !d.DepthBound && !d.Unreadable && d.invocationResult(ch, c).Level == 0 && d.missing(ch) {
			return Result{Level: 3, Outcome: NotObserved, Reason: "precondition_unmet"}
		}
	}
	return Result{}
}
