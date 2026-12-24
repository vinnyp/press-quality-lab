package decide

import (
	"bytes"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func argumentProbe(ch plan.Check) bool { return ArgumentProbe(ch) }

// ArgumentProbe identifies the shared offline argument probes.
func ArgumentProbe(ch plan.Check) bool {
	switch ch.Preimage["probe"] {
	case "unknown_flag", "flag_named", "long_argument":
		return !ch.Mode.IsLive()
	}
	return false
}

func probeCause(cause string) Result {
	reason := Reason("precondition_unmet")
	if cause == "stream_cut" {
		reason = "harness_fault"
	}
	return Result{Outcome: NotObserved, Reason: reason, Cause: cause, Level: 7}
}

func probeSuccess(ch plan.Check, code int) bool {
	codes := array(object(ch.Preimage["parameters"])["exit_codes"])
	if codes == nil {
		return code == 0
	}
	for _, value := range codes {
		if strictjson.EqualJSON(value, strictjson.Number(strconv.Itoa(code))) {
			return true
		}
	}
	return false
}

func probeCrash(run observe.Run) bool {
	crash, _, err := observe.ProbeCrash(run)
	if err != nil {
		panic(err)
	}
	return crash
}

func runAttribution(run observe.Run) observe.Attribution {
	attribution, err := observe.Attribute(run)
	if err != nil {
		panic(err)
	}
	return attribution
}

func probeEnd(c observe.Controls, run observe.Run) Result {
	switch runAttribution(run) {
	case observe.Unconfined:
		return Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Level: 1}
	case observe.CouldNotStart:
		return Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}
	case observe.ConfinementKill:
		return Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Cause: "confined_kill", Level: 7}
	case observe.BudgetKill:
		if run.End.RunningAtBudget && c.KnownFastWithin {
			return Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}
		}
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	case observe.EngineKill:
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	case observe.Crashed, observe.Exited:
		return Result{}
	default:
		panic("QO5: unknown probe attribution")
	}
}

func probes(ch plan.Check, c observe.Controls, e Evidence) Result {
	if len(e.Invocations) != 2 {
		panic(&plan.Fault{Rule: "QP15", Cause: "missing shared probe runs"})
	}
	ordinary, target := e.Invocations[0].Run, e.Invocations[1].Run
	// QO1 on either read precedes the ordinary control.
	if !ordinary.Markers.Confinement || !target.Markers.Confinement {
		return Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Level: 1}
	}
	r := probeEnd(c, ordinary)
	if r.Level != 0 && r.FailureKind != "over_budget" {
		return r
	}
	if r.Level != 0 || probeCrash(ordinary) || !probeSuccess(ch, ordinary.End.Code) {
		return probeCause("ordinary_run_failed")
	}
	// QP19: a declared code other than 0 with a cut standard error may hide a
	// crash, so the ordinary run cannot support a hold.
	controlCut := ordinary.End.Code != 0 && ordinary.StderrCut
	r = probeEnd(c, target)
	if r.Level != 0 {
		if ch.Preimage["probe"] == "flag_named" && r.FailureKind == "over_budget" {
			return probeCause("flag_check_not_held")
		}
		return r
	}
	if ch.Preimage["probe"] == "long_argument" {
		if probeCrash(target) {
			return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
		}
		if controlCut || target.End.Code != 0 && target.StderrCut {
			return probeCause("stream_cut")
		}
		return Result{Outcome: "held", Level: 7}
	}
	r = unknownFlag(ch, target)
	if r.Outcome == "held" && controlCut {
		r = probeCause("stream_cut")
	}
	if ch.Preimage["probe"] == "unknown_flag" {
		return r
	}
	if r.Outcome != "held" {
		return probeCause("flag_check_not_held")
	}
	needle := []byte("pql-no-such-flag-7b3e")
	if bytes.Contains(target.Stdout, needle) || bytes.Contains(target.Stderr, needle) {
		return Result{Outcome: "held", Level: 7}
	}
	if target.StdoutCut {
		return probeCause("stream_cut")
	}
	return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
}

func unknownFlag(ch plan.Check, run observe.Run) Result {
	// A zero exit precedes the crash rule, as QP16 orders it.
	if runAttribution(run) == observe.Exited && run.End.Code == 0 {
		return Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}
	}
	if probeCrash(run) {
		return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
	}
	if probeSuccess(ch, run.End.Code) {
		return probeCause("rejection_is_success")
	}
	if run.StderrCut {
		return probeCause("stream_cut")
	}
	return Result{Outcome: "held", Level: 7}
}
