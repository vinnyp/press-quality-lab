package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"runtime"
	"strconv"
	"time"
)

// liveRun preserves launch and measurement facts without deciding an outcome.
// Copy changes have no launch facts, as the collection copy guard requires.
func liveRun(r unconfined.Result) (observe.Run, error) {
	if r.HomeUnavailable {
		return unreadableHomeRun(observe.Spec{}), nil
	}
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
		End: observe.End{Code: r.ExitCode, Signal: int(r.Signal), SignalName: liveSignalName(int(r.Signal)), EngineKilled: r.EngineKilled,
			BudgetExpired: t.OverBudget, RunningAtBudget: r.EngineKilled && t.OverBudget},
		Live: &observe.LiveFacts{CouldNotStart: r.CouldNotStart, Timing: observe.LiveTiming{
			Budget: t.Budget, Deadline: t.Deadline, Ceiling: t.Ceiling, Elapsed: t.Elapsed,
			OverBudget: t.OverBudget, AtCeiling: t.AtCeiling, CallsExceeded: t.CallsExceeded,
			RemoteFailed: t.RemoteFailed, KnownFastWithin: t.KnownFastWithin,
			Extended: t.Extended,
		}},
	}, nil
}

// liveIntervals is implemented by RelayClient. Binding happens inside Observe,
// after pipe preparation, at the invocation's own monotonic clock origin.
type liveIntervals interface {
	BudgetIntervals(string, time.Time) unconfined.Intervals
}

func observeLive(source *unconfined.Source, inv unconfined.Invocation, relay liveIntervals, id string) (observe.Run, error) {
	result, err := observeLiveResult(source, inv, relay, id)
	run, mappingErr := liveRun(result)
	return run, errors.Join(err, mappingErr)
}

func observeLiveResult(source *unconfined.Source, inv unconfined.Invocation, relay liveIntervals, id string) (unconfined.Result, error) {
	if relay != nil {
		inv.RelayAt = func(start time.Time) unconfined.Intervals { return relay.BudgetIntervals(id, start) }
	}
	return source.Observe(inv)
}

// Signal numbers differ between the two supported hosts. Unknown signals keep
// their number and an explicit name, avoiding the projection's Darwin fallback.
func liveSignalName(signal int) string {
	if signal == 0 {
		return ""
	}
	names := []string{"", "SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGEMT", "SIGFPE", "SIGKILL", "SIGBUS", "SIGSEGV", "SIGSYS", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGURG", "SIGSTOP", "SIGTSTP", "SIGCONT", "SIGCHLD", "SIGTTIN", "SIGTTOU", "SIGIO", "SIGXCPU", "SIGXFSZ", "SIGVTALRM", "SIGPROF", "SIGWINCH", "SIGINFO", "SIGUSR1", "SIGUSR2"}
	if runtime.GOOS == "linux" {
		names = []string{"", "SIGHUP", "SIGINT", "SIGQUIT", "SIGILL", "SIGTRAP", "SIGABRT", "SIGBUS", "SIGFPE", "SIGKILL", "SIGUSR1", "SIGSEGV", "SIGUSR2", "SIGPIPE", "SIGALRM", "SIGTERM", "SIGSTKFLT", "SIGCHLD", "SIGCONT", "SIGSTOP", "SIGTSTP", "SIGTTIN", "SIGTTOU", "SIGURG", "SIGXCPU", "SIGXFSZ", "SIGVTALRM", "SIGPROF", "SIGWINCH", "SIGIO", "SIGPWR", "SIGSYS"}
	}
	if signal > 0 && signal < len(names) {
		return names[signal]
	}
	return "SIG" + strconv.Itoa(signal)
}
