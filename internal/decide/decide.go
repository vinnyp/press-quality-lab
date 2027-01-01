// Package decide assigns per-check evidence resolutions without I/O or verdicts.
package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
)

type Outcome string
type Reason string

const NotObserved Outcome = "not_observed"
const NetworkUnverifiable Reason = "network_unverifiable"

// ReplayMaskDetail is display evidence from QL70, outside the judge input.
type ReplayMaskDetail struct {
	Guarded, Marked, LiveOutcome, NextAction string
}

type Result struct {
	ReplayMask    *ReplayMaskDetail
	Rows          *RowCounts
	Refusal       *RefusalResult
	Unasserted4xx bool
	// MissingRead lists credential names for QL47 scorecard detail only.
	MissingRead string
	// ComparisonDetail explains an already resolved comparison on the scorecard only.
	ComparisonDetail     string
	Fault                error
	CauseExchange        string
	Cause                string
	Expected             any
	TargetSize           *int64
	PreconditionObserved *bool
	FailureKind          string
	Outcome              Outcome
	Reason               Reason
	Level                int
}

// Evidence contains only runs actually made for this check, never planned keys.
type Evidence struct {
	Refusal *observe.RefusalFacts
	// exchangeKey belongs to the invocation currently being decided.
	exchangeKey    observe.Key
	KeyLeak        *observe.KeyLeakFacts
	RecordingBound bool
	Captures       []observe.Invocation
	Earlier        map[string]Result
	Membership     map[string]bool
	Invocations    []observe.Invocation
	Discovery      *Discovery
}
type level func(plan.Check, observe.Controls, Evidence) Result

var levels = [...]level{level2, level3, level4, level5, level6, level7, level8}

// Resolve tries every level in specification order until one decides.
func Resolve(ch plan.Check, controls observe.Controls, facts Evidence) Result {
	if IsExclusionGap(ch) {
		return exclusionGap()
	}
	ch = CommonCheck(ch)
	if ch.Mode.IsLive() && !facts.RecordingBound {
		if fault := LiveDecisionFault(ch); fault != nil {
			return Result{Fault: fault, Level: 8}
		}
	}
	for _, inv := range append(append([]observe.Invocation(nil), facts.Invocations...), facts.Captures...) {
		run := inv.Run
		if ch.Mode.IsLive() && run.CopyChanged {
			// A refused launch may still carry the source's home observations.
			run.Details.Home = observe.HomeChanges{}
		}
		if run.CopyChanged && !reflect.DeepEqual(run, observe.Run{CopyChanged: true}) {
			panic(&plan.Fault{Rule: "QH8", Cause: "changed copy carries launch facts"})
		}
	}
	for _, step := range modeLevels(ch.Mode) {
		r := step(ch, controls, facts)
		if r.Level != 0 {
			if ch.Mode.IsLive() && (r.Outcome == "held" || r.Outcome == "not_held") {
				r.Unasserted4xx = unasserted4xx(ch, facts)
			}
			if RefusalProbe(ch) && facts.Refusal != nil && r.Refusal == nil {
				for _, inv := range refusalRuns(facts.Refusal) {
					if inv != nil {
						r.Refusal = refusalDetail(facts.Refusal, refusalBaseline(ch, facts.Refusal))
						break
					}
				}
			}
			return rowsResult(ch, facts, authoredFields(ch, facts, r))
		}
	}
	panic("precedence table has no terminal level")
}
func object(v any) strictjson.Object {
	o, ok := v.(strictjson.Object)
	if !ok {
		return nil
	}
	return o
}

// dependency inspects only the positions QS5 permits, excluding literal data.
func dependency(v any, mode plan.Mode) bool {
	s := object(v)
	for _, key := range []string{"binary", "declared_count", "seed", "store", "secret"} {
		if key == "secret" && mode.IsLive() {
			continue
		}
		if placeholder(s[key]) {
			return true
		}
	}
	for _, value := range object(s["facts"]) {
		if placeholder(value) {
			return true
		}
	}
	for _, value := range array(s["commands"]) {
		c := object(value)
		if placeholder(c["class"]) || placeholder(c["writes"]) {
			return true
		}
	}
	if mode.IsLive() && liveDependency(object(s["live"])) {
		return true
	}
	return false
}

// BeforeInvocationsWithEvidence includes the already completed discovery walk.
func BeforeInvocationsWithEvidence(ch plan.Check, c observe.Controls, e Evidence) Result {
	if IsExclusionGap(ch) {
		return exclusionGap()
	}
	ch = CommonCheck(ch)
	table := modeLevels(ch.Mode)
	beforeComputations := 4
	if ch.Mode.IsLive() {
		beforeComputations = 5
	}
	for _, step := range table[:beforeComputations] {
		if r := step(ch, c, e); r.Level != 0 {
			return r
		}
	}
	return Result{}
}

// BeforeRunbookInvocation keeps execution brakes separate from QA7's check result.
// QL43 sends later live steps even when their checks take earlier_step_failed.
func BeforeRunbookInvocation(ch plan.Check, c observe.Controls, e Evidence) Result {
	if !ch.Mode.IsLive() {
		return BeforeInvocationsWithEvidence(ch, c, e)
	}
	if IsExclusionGap(ch) {
		return exclusionGap()
	}
	ch = CommonCheck(ch)
	for _, step := range []level{liveLevel1, level2, level3, liveLevel5} {
		if r := step(ch, c, e); r.Level != 0 {
			return r
		}
	}
	return Result{}
}

// modeLevels selects the current offline or live precedence table.
func modeLevels(mode plan.Mode) []level {
	if mode.IsLive() {
		return []level{liveLevel1, level2, level3, level4, liveLevel5, liveLevel6, liveLevel7, liveLevel8}
	}
	return levels[:]
}
