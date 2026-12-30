package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

func level7(ch plan.Check, c observe.Controls, e Evidence) Result {
	if r := leftoverGroup(ch, e); r.Level != 0 {
		return r
	}
	if RefusalProbe(ch) {
		return refusal(ch, c, e)
	}
	if ArgumentProbe(ch) {
		return probes(ch, c, e)
	}
	if ch.Preimage["probe"] == "discovery" {
		if e.Discovery == nil {
			panic(&plan.Fault{Rule: "QO7", Cause: "discovery check lacks discovery facts"})
		}
		return e.Discovery.invocationResult(ch, c)
	}
	if ch.Preimage["probe"] == "planted_secret" {
		r := plantedSecret(ch, c, e)
		if r.Level == 7 {
			return r
		}
		return Result{}
	}
	if ch.Preimage == nil {
		panic(&plan.Fault{Rule: "QO2", Cause: "check lacks preimage"})
	}
	for _, invocation := range e.Invocations {
		if invocation.Key["computation"] != nil {
			continue
		}
		if r := invocationOutcome(ch, c, invocation.Run, e); r.Level != 0 {
			return r
		}
	}
	return Result{}
}

// InvocationOutcome decides QO1 to QO5 for a single subject invocation.
// Discovery limits this helper to QO1 to QO4 in its QO7 combination.
func InvocationOutcome(ch plan.Check, c observe.Controls, run observe.Run) Result {
	return invocationOutcome(ch, c, run, Evidence{})
}

func invocationOutcome(ch plan.Check, c observe.Controls, run observe.Run, e Evidence) Result {
	if run.HomeUnavailable {
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	}
	if ch.Mode.IsLive() {
		return liveInvocationOutcome(ch, run, e)
	}
	a, err := observe.OfflineAttribute(run)
	if err != nil {
		panic(err)
	}
	switch a {
	case observe.CouldNotStart:
		return Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}
	case observe.BudgetKill:
		if run.End.RunningAtBudget && c.KnownFastWithin {
			return Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}
		}
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	case observe.EngineKill:
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	case observe.Crashed:
		return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
	case observe.Exited:
		if !acceptedCodeWithEvidence(ch, run.End.Code, e) {
			return Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}
		}
		return Result{}
	case observe.Unconfined, observe.ConfinementKill:
		panic("legacy confinement attribution in offline grade")
	default:
		panic("QO5: unknown attribution")
	}
}

// AcceptedInvocationCode uses the planted invocation's own listed command.
func AcceptedInvocationCode(ch plan.Check, key observe.Key, code int) bool {
	if ch.Preimage["probe"] == "planted_secret" {
		pre := plan.Object{}
		for k, v := range ch.Preimage {
			pre[k] = v
		}
		pre["words"] = key["words"]
		ch.Preimage = pre
	}
	return acceptedCode(ch, code)
}

func acceptedCode(ch plan.Check, code int) bool {
	return acceptedCodeWithEvidence(ch, code, Evidence{})
}
func acceptedCodeWithEvidence(ch plan.Check, code int, e Evidence) bool {
	p := ch.Preimage
	var codes strictjson.Array
	switch {
	case p["predicate"] == "exit_code":
		codes = strictjson.Array{Expected(ch, e)}
	case p["probe"] == "bare" || p["probe"] == "exit_codes":
		codes = array(object(p["parameters"])["exit_codes"])
	case ch.Mode.IsLive() && p["family"] == nil && object(p["invocation"])["tool"] != nil:
		codes = array(object(p["parameters"])["exit_codes"])
	case p["probe"] == nil && object(p["parameters"])["exit_codes"] != nil:
		codes = array(object(p["parameters"])["exit_codes"])
	default:
		words := array(p["words"])
		best := -1
		for _, v := range array(ch.Subject["commands"]) {
			cmd := object(v)
			prefix := array(cmd["words"])
			if len(prefix) > len(words) || len(prefix) <= best {
				continue
			}
			match := true
			for i, w := range prefix {
				if w != words[i] {
					match = false
					break
				}
			}
			if match {
				best = len(prefix)
				codes = array(cmd["exit_codes"])
			}
		}
	}
	if codes == nil {
		return code == 0
	}
	for _, v := range codes {
		if strictjson.EqualJSON(v, strictjson.Number(strconv.Itoa(code))) {
			return true
		}
	}
	return false
}

// leftoverGroup is step 9, after computations and before invocation rules.
func leftoverGroup(ch plan.Check, e Evidence) Result {
	if ch.Preimage["probe"] == "planted_secret" {
		return Result{}
	}
	runs := append([]observe.Invocation(nil), e.Invocations...)
	if ch.Preimage["probe"] == "discovery" && e.Discovery != nil {
		runs = append(runs, e.Discovery.Invocations...)
	}
	if e.Refusal != nil {
		for _, inv := range refusalRuns(e.Refusal) {
			if inv != nil {
				runs = append(runs, *inv)
			}
		}
	}
	for _, inv := range runs {
		if inv.Run.GroupLeft {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
		}
	}
	return Result{}
}
