package decide

import (
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// Discovery contains facts accumulated by the walk, shared by generated checks.
type Discovery struct {
	Help            subject.HelpStatements
	Ran             bool
	FoundCount      int
	DeclaredFound   []bool
	Missing         bool
	Undeclared      bool
	Names           []plan.Array
	RequestBound    bool
	DepthBound      bool
	UndeclaredNames []plan.Array
	UndeclaredCount int
	FoundCut        bool
	UndeclaredCut   bool
	Unreadable      bool
	Invocations     []observe.Invocation
}

func (d *Discovery) missing(ch plan.Check) bool {
	return d.Missing
}

func (d *Discovery) hasDiscoveryRequest() bool {
	for _, inv := range d.Invocations {
		if inv.Run.Live != nil && len(inv.Run.Live.Exchanges) > 0 {
			return true
		}
	}
	return false
}

// DiscoveryInvocation decides only QO1 to QO4, leaving every other end to QD5.
func DiscoveryInvocation(ch plan.Check, c observe.Controls, run observe.Run) Result {
	if run.HomeUnavailable {
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
	}
	if ch.Mode.IsLive() {
		r := liveInvocationOutcome(ch, run, Evidence{})
		if r.FailureKind == "crashed" || r.FailureKind == "wrong_exit" || run.End.EngineKilled && r.Reason == "harness_fault" && r.Cause == "" {
			return Result{}
		}
		return r
	}
	a, err := observe.OfflineAttribute(run)
	if err != nil {
		panic(err)
	}
	switch a {
	case observe.CouldNotStart, observe.BudgetKill:
		return InvocationOutcome(ch, c, run)
	case observe.Exited, observe.EngineKill, observe.Crashed:
		return Result{}
	case observe.Unconfined, observe.ConfinementKill:
		panic("legacy confinement attribution in offline grade")
	default:
		panic("unknown discovery attribution")
	}
}

func (d *Discovery) invocationResult(ch plan.Check, c observe.Controls) Result {
	if ch.Mode.IsLive() {
		var best Result
		priority := 100
		for _, inv := range d.Invocations {
			// QL21: level 5 decides the changed copy; other checks keep running.
			if inv.Run.CopyChanged {
				continue
			}
			own := ch
			own.Preimage = plan.Object{"family": "discovery", "probe": "discovery"}
			r, step := liveInvocationDecision(own, inv.Run, Evidence{})
			// QL42 step 20 leaves discovery's crashes to QD5; its exit codes
			// likewise belong to QD5 rather than step 24.
			if r.FailureKind == "crashed" || r.FailureKind == "wrong_exit" || inv.Run.End.EngineKilled && r.Reason == "harness_fault" && r.Cause == "" {
				continue
			}
			if r.Level != 0 && step < priority {
				best, priority = r, step
			}
		}
		return best
	}

	for _, invocation := range d.Invocations {
		if r := DiscoveryInvocation(ch, c, invocation.Run); r.Level != 0 {
			return r
		}
	}
	return Result{}
}

// DiscoveryOverride applies QS5's QD3 trigger after all checks have resolved.
func DiscoveryOverride(ch plan.Check, result Result, d *Discovery) Result {
	if d == nil || !d.Ran || d.missing(ch) {
		return result
	}
	if !d.Undeclared {
		return result
	}

	return finalOverride(ch, result, true)
}

func discoveryLevel8(ch plan.Check, d *Discovery) Result {
	if d == nil {
		panic(&plan.Fault{Rule: "QD2", Cause: "discovery check lacks walk facts"})
	}
	if !d.Ran {
		panic("QD2: discovery reached level 8 without a walk")
	}
	if ch.Mode.IsLive() && d.hasDiscoveryRequest() {
		return Result{Level: 8, Outcome: NotObserved, Reason: "precondition_unmet", Cause: "discovery_request"}
	}
	if ch.Mode.IsLive() {
		for _, inv := range d.Invocations {
			if inv.Run.Live != nil && observe.LiveEngineEnded(inv.Run.End, inv.Run.Live.Timing) {
				return Result{Level: 8, Outcome: NotObserved, Reason: "precondition_unmet"}
			}
		}
	}
	if d.RequestBound || d.DepthBound || d.Unreadable || d.missing(ch) {
		return Result{Level: 8, Outcome: NotObserved, Reason: "precondition_unmet"}
	}
	count, ok := ch.Subject["declared_count"].(strictjson.Number)
	if !ok {
		panic("discovery count is not a number")
	}
	if !strictjson.EqualJSON(count, strictjson.Number(strconv.Itoa(d.FoundCount))) {
		return Result{Level: 8, Outcome: "not_held", FailureKind: "predicate"}
	}
	if !ch.Mode.IsLive() {
		// A command that was found and counted but never declared has no statement.
		unstated := d.Undeclared
		for _, v := range array(ch.Subject["commands"]) {
			c := object(v)
			if ch.Subject["subject_file_version"] != "1.5" {
				unstated = true
			} else if _, present := c["changes_remote"]; !present {
				unstated = true
			}
		}
		if unstated {
			return Result{Level: 8, Outcome: NotObserved, Reason: "input_missing", Cause: "remote_effect_unstated"}
		}
	}
	return Result{Level: 8, Outcome: "held"}
}
