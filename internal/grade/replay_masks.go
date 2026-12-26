package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// replayMaskControls runs after collection's QS5 override, before divergence,
// then marks only checks that remain red. No live or offline caller reaches it.
func replayMaskControls(checks []collect.Check, p plan.Plan, set *ReplaySet, in snapshot) error {
	if set == nil {
		return nil
	}
	var served []decide.ReplayInvocation
	if set.Served != nil {
		served = set.Served()
	}
	if served == nil {
		for _, ch := range checks {
			if len(ch.Invocations) > 0 {
				return failure(70, "QE16", "replay served responses unavailable")
			}
		}
	}
	same := replayRecordedBinaries(set, in)
	for i := range checks {
		ch := &checks[i]
		if ch.Plan.Preimage["family"] == "key_leak" {
			continue
		}
		live := replayLiveOutcome(set, ch.Plan.ID)
		judged := ch.Result.Outcome == "held" || ch.Result.Outcome == "not_held"
		if set.Facts["recording_version"] != "1" || !judged || same && live == string(ch.Result.Outcome) {
			continue
		}
		own := replayDependencyCheck(*ch)
		for _, x := range decide.ReplayDependencies(own, p, served, true) {
			if !x.Broken {
				continue
			}
			ch.Result = decide.Result{Rows: ch.Result.Rows, Outcome: decide.NotObserved, Reason: "input_missing", Cause: "recorded_body_broken", CauseExchange: x.Name, Level: 26, ReplayMask: &decide.ReplayMaskDetail{Guarded: x.Name, LiveOutcome: live}}
			break
		}
	}
	replayDivergence(checks, set, in)
	for i := range checks {
		ch := &checks[i]
		if ch.Plan.Preimage["family"] == "key_leak" || ch.Result.Outcome != "not_held" {
			continue
		}
		live := replayLiveOutcome(set, ch.Plan.ID)
		own := replayDependencyCheck(*ch)
		for _, x := range decide.ReplayDependencies(own, p, served, false) {
			if !x.Masked {
				continue
			}
			action := "A response this check depends on holds a mask, which may be the cause. A live grade settles it."
			if live == "not_held" {
				action = "This check was also red in the live grade."
			}
			ch.Result.ReplayMask = &decide.ReplayMaskDetail{Marked: x.Name, LiveOutcome: live, NextAction: action}
			break
		}
	}
	return nil
}

func replayDependencyCheck(ch collect.Check) plan.Check {
	own := ch.Plan
	own.Keys = append([]plan.Object(nil), own.Keys...)
	for _, inv := range ch.Invocations {
		own.Keys = append(own.Keys, plan.Object(inv.Key))
	}
	return own
}

func replayLiveOutcome(set *ReplaySet, id string) string {
	if outcome, ok := set.Outcomes[id]; ok {
		return stringValue(outcome["outcome"])
	}
	return "none"
}
