package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"time"
)

// liveRun preserves launch and measurement facts without deciding an outcome.
// Copy changes have no launch facts, as the collection copy guard requires.
func liveRun(r unconfined.Result) (observe.Run, error) {
	if r.CopyChanged {
		return observe.Run{CopyChanged: true}, nil
	}
	t := r.Timing
	if t.Budget <= 0 {
		return observe.Run{}, &plan.Fault{Rule: "QL8", Cause: "live invocation budget is not positive"}
	}
	return observe.Run{
		Stdout: r.Stdout, Stderr: r.Stderr,
		StdoutSeen: r.StdoutSeen, StderrSeen: r.StderrSeen,
		StdoutCut: r.StdoutCut, StderrCut: r.StderrCut,
		End: observe.End{Code: r.ExitCode, Signal: int(r.Signal), EngineKilled: r.EngineKilled,
			BudgetExpired: t.OverBudget, RunningAtBudget: r.EngineKilled && t.OverBudget},
		Live: &observe.LiveFacts{CouldNotStart: r.CouldNotStart, Timing: observe.LiveTiming{
			Budget: t.Budget, Deadline: t.Deadline, Ceiling: t.Ceiling, Elapsed: t.Elapsed,
			OverBudget: t.OverBudget, AtCeiling: t.AtCeiling, CallsExceeded: t.CallsExceeded,
			RemoteFailed: t.RemoteFailed, KnownFastWithin: t.KnownFastWithin,
		}},
	}, nil
}

// liveIntervals is implemented by RelayClient. Binding happens inside Observe,
// after pipe preparation, at the invocation's own monotonic clock origin.
type liveIntervals interface {
	BudgetIntervals(string, time.Time) unconfined.Intervals
}

func observeLive(source *unconfined.Source, inv unconfined.Invocation, relay liveIntervals, id string) (observe.Run, error) {
	if relay != nil {
		inv.RelayAt = func(start time.Time) unconfined.Intervals { return relay.BudgetIntervals(id, start) }
	}
	result, err := source.Observe(inv)
	run, mappingErr := liveRun(result)
	return run, errors.Join(err, mappingErr)
}
