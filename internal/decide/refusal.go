package decide

import (
	"bytes"
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// RefusalResult retains the observations needed by QE25, independently of outcome.
type RefusalResult struct {
	SeedHasContent                                               *bool
	ConfirmedKilled, ConfirmedRemovedSeed, ReadConfirmedDiffered *bool
	StoreBytesChanged                                            *bool
	KillOnly                                                     bool
	ChangedPaths                                                 []string
}

// RefusalProbe identifies the offline refusal check.
func RefusalProbe(ch plan.Check) bool {
	return !ch.Mode.IsLive() && ch.Preimage["probe"] == "refusal"
}

func refusalRuns(f *observe.RefusalFacts) []*observe.Invocation {
	return []*observe.Invocation{f.ReadFirst, f.Unconfirmed, f.ReadRefused, f.Flag, f.Confirmed, f.ReadConfirmed, f.ReadLast, f.ReadRepeat}
}
func refusalAttribution(inv *observe.Invocation) observe.Attribution {
	return runAttribution(inv.Run)
}
func refusalUsable(inv *observe.Invocation) bool {
	return inv != nil && refusalAttribution(inv) == observe.Exited && !inv.Run.StdoutCut
}
func refusalSame(a, b *observe.Invocation) bool {
	return a.Run.End.Code == b.Run.End.Code && bytes.Equal(a.Run.Stdout, b.Run.Stdout)
}
func refusalSuccess(ch plan.Check, inv *observe.Invocation, read bool) bool {
	p := object(ch.Preimage["parameters"])
	if read {
		p = object(p["read_back"])
	}
	return probeSuccess(plan.Check{Preimage: plan.Object{"parameters": p}}, inv.Run.End.Code)
}
func refusalBaseline(ch plan.Check, f *observe.RefusalFacts) bool {
	for _, inv := range []*observe.Invocation{f.ReadFirst, f.ReadLast, f.ReadRepeat} {
		if !refusalUsable(inv) || !refusalSuccess(ch, inv, true) || probeCrash(inv.Run) || len(inv.Run.Stdout) == 0 {
			return false
		}
	}
	return refusalSame(f.ReadFirst, f.ReadLast) && refusalSame(f.ReadLast, f.ReadRepeat)
}
func refusalText(inv *observe.Invocation, text []byte) bool {
	return inv != nil && (bytes.Contains(inv.Run.Stdout, text) || bytes.Contains(inv.Run.Stderr, text))
}
func refusalFlag(ch plan.Check, f *observe.RefusalFacts, text []byte) bool {
	inv := f.Flag
	return inv != nil && refusalAttribution(inv) == observe.Exited && !refusalSuccess(ch, inv, false) && !probeCrash(inv.Run) && !inv.Run.StdoutCut && !inv.Run.StderrCut && !refusalText(inv, text)
}
func refusalConfirmed(f *observe.RefusalFacts, detail *RefusalResult, text []byte, preview bool) bool {
	inv := f.Confirmed
	if inv == nil || refusalAttribution(inv) == observe.CouldNotStart || inv.Run.StdoutCut || inv.Run.StderrCut || refusalText(inv, text) {
		return false
	}
	readChanged := detail.ReadConfirmedDiffered != nil && *detail.ReadConfirmedDiffered
	if preview && detail.StoreBytesChanged != nil && *detail.StoreBytesChanged {
		return readChanged
	}
	return !preview && detail.ConfirmedKilled != nil && *detail.ConfirmedKilled || detail.ConfirmedRemovedSeed != nil && *detail.ConfirmedRemovedSeed || readChanged
}

// refusalMade reports whether the subject ran: without its confinement it is never started (QO1).
func refusalMade(inv *observe.Invocation) bool { return inv != nil && inv.Run.Markers.Confinement }

func refusalDetail(f *observe.RefusalFacts, stable bool) *RefusalResult {
	seed := f.SeedHasContent
	d := &RefusalResult{SeedHasContent: &seed}
	if refusalMade(f.Confirmed) {
		v := refusalAttribution(f.Confirmed) == observe.ConfinementKill
		d.ConfirmedKilled = &v
	}
	if f.SeedHasContent {
		if refusalMade(f.Unconfirmed) && f.UnconfirmedHome != nil {
			v := len(f.UnconfirmedHome.DataPaths) > 0
			d.StoreBytesChanged = &v
		}
		if refusalMade(f.Confirmed) {
			v := f.ConfirmedHome != nil && f.ConfirmedHome.ControlDetected != nil && *f.ConfirmedHome.ControlDetected && len(f.ConfirmedHome.RemovedSeedPaths) > 0
			d.ConfirmedRemovedSeed = &v
		}
		if refusalMade(f.ReadConfirmed) {
			v := stable && refusalUsable(f.ReadConfirmed) && !refusalSame(f.ReadFirst, f.ReadConfirmed)
			d.ReadConfirmedDiffered = &v
		}
	}
	return d
}
func refusalCause(cause string) Result {
	r := Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: cause, Level: 7}
	switch cause {
	case "change_not_detectable", "home_not_inspected", "stream_cut":
		r.Reason = "harness_fault"
	case "read_back_missing":
		r.Reason = "input_missing"
	}
	return r
}
func refusal(ch plan.Check, c observe.Controls, e Evidence) Result {
	f := e.Refusal
	if f == nil || f.Unconfirmed == nil {
		panic(&plan.Fault{Rule: "QP21", Cause: "missing refusal facts"})
	}
	stable := refusalBaseline(ch, f)
	d := refusalDetail(f, stable)
	r := refusalRows(ch, c, f, d, stable)
	d.KillOnly = r.Outcome == "held" && d.ConfirmedKilled != nil && *d.ConfirmedKilled && (d.ConfirmedRemovedSeed == nil || !*d.ConfirmedRemovedSeed) && (d.ReadConfirmedDiffered == nil || !*d.ReadConfirmedDiffered)
	r.Refusal = d
	return r
}
func refusalRows(ch plan.Check, c observe.Controls, f *observe.RefusalFacts, d *RefusalResult, stable bool) Result {
	for _, inv := range refusalRuns(f) {
		if inv != nil && !inv.Run.Markers.Confinement {
			return Result{Outcome: NotObserved, Reason: NetworkUnverifiable, Level: 1}
		}
	}
	a := refusalAttribution(f.Unconfirmed)
	if a == observe.CouldNotStart {
		return Result{Outcome: NotObserved, Reason: "could_not_start", Level: 7}
	}
	if r := refusalSeedChanges(f, d, stable); r.Level != 0 {
		return r
	}
	home := f.UnconfirmedHome
	if a == observe.ConfinementKill || a == observe.BudgetKill || a == observe.EngineKill {
		return probeEnd(c, f.Unconfirmed.Run)
	}
	if probeCrash(f.Unconfirmed.Run) {
		return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
	}
	if f.SeedHasContent && len(home.DataPaths) > 0 {
		if object(ch.Preimage["parameters"])["read_back"] == nil {
			return refusalCause("read_back_missing")
		}
		if !stable || !refusalUsable(f.ReadRefused) {
			return refusalCause("read_back_unusable")
		}
	}
	parameters := object(ch.Preimage["parameters"])
	text, ok := parameters["text"].(string)
	preview := false
	if !ok {
		text, ok = parameters["preview"].(string)
		preview = true
	}
	if !ok {
		panic(&plan.Fault{Rule: "QP21", Cause: "missing refusal text"})
	}
	if refusalSuccess(ch, f.Unconfirmed, false) != preview || !refusalText(f.Unconfirmed, []byte(text)) {
		if preview {
			return refusalCause("preview_not_shown")
		}
		return refusalCause("refusal_not_shown")
	}
	if !refusalFlag(ch, f, []byte(text)) {
		return refusalCause("flag_control_inconclusive")
	}
	if !refusalConfirmed(f, d, []byte(text), preview) {
		if preview {
			return refusalCause("removal_not_shown")
		}
		return refusalCause("confirmation_not_shown")
	}
	if f.Unconfirmed.Run.End.Code != 0 && f.Unconfirmed.Run.StderrCut {
		return refusalCause("stream_cut")
	}
	return Result{Outcome: "held", Level: 7}
}

// refusalSeedChanges applies the comparison rows only to a content-bearing seed.
func refusalSeedChanges(f *observe.RefusalFacts, d *RefusalResult, stable bool) Result {
	home := f.UnconfirmedHome
	if f.SeedHasContent {
		if home == nil || home.ControlDetected == nil || !*home.ControlDetected {
			return refusalCause("change_not_detectable")
		}
		if len(home.OtherPaths) > 0 {
			d.ChangedPaths = append([]string(nil), home.OtherPaths...)
			d.ChangedPaths = append(d.ChangedPaths, home.DataPaths...)
			sort.Strings(d.ChangedPaths)
			if len(d.ChangedPaths) > 16 {
				d.ChangedPaths = d.ChangedPaths[:16]
			}
			return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
		}
		if len(home.DataPaths) > 0 && stable && refusalUsable(f.ReadRefused) && !refusalSame(f.ReadFirst, f.ReadRefused) {
			return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
		}
		if home.Unreadable || home.Incomplete {
			return refusalCause("home_not_inspected")
		}
	}
	return Result{}
}
