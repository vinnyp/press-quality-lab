package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// IsExclusionGap identifies QL68's decision, which no run or override changes.
func IsExclusionGap(ch plan.Check) bool {
	return ch.Mode.IsLive() && ch.Preimage["family"] == "exclusion" && ch.Preimage["probe"] == "gap"
}
func exclusionGap() Result {
	return Result{Outcome: NotObserved, Reason: "input_missing", Cause: "no_credit_left", Level: 1}
}
func hintCheck(ch plan.Check) bool {
	return ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "hints"
}

// HintContradicts reports whether either tool hint contradicts its declaration (QL66).
func HintContradicts(decl plan.Object, h observe.ToolHints) bool {
	return decl["remote_effect"] == "writes" && h.ReadOnly == true || decl["destructive"] == true && h.Destructive == false
}
func mcpHints(ch plan.Check, e Evidence) Result {
	if len(e.Invocations) == 0 {
		return comparisonFault("listing_incomplete")
	}
	run := e.Invocations[0].Run
	if run.Live == nil || run.Live.MCP == nil {
		return comparisonFault("listing_incomplete")
	}
	m := run.Live.MCP
	incomplete := func(m *observe.MCPFacts) bool {
		return m != nil && (m.Kind != "result" || m.Faulted || m.Cut || m.Crashed || m.ServerEnded)
	}
	if incomplete(m) || incomplete(m.Start) || run.End.BudgetExpired || run.Live.Timing.OverBudget {
		return comparisonFault("listing_incomplete")
	}
	for _, v := range array(object(ch.Preimage["parameters"])["tools"]) {
		decl := object(v)
		for _, h := range m.Hints {
			if h.Name == decl["name"] && HintContradicts(decl, h) {
				return Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
			}
		}
	}
	return Result{Outcome: "held", Level: 8}
}
