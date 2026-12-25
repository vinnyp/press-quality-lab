package decide

import (
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// liveShortfall is QL42 step 23. Only upstream calls count; a successful
// invocation with every exchange answered can expose the missing calls.
func liveShortfall(ch plan.Check, run observe.Run) Result {
	family := ch.Preimage["family"]
	if family == "discovery" || family == "error_path" || family == "key_leak" || family == "sync" && ch.Preimage["probe"] != "run" || family == "source_label" && ch.Preimage["probe"] == "store" || requestPredicate(ch) {
		return Result{}
	}
	if family == "sync" && object(object(ch.Preimage["parameters"])["requests"]) != nil {
		return Result{} // The pinned sequence's continuation decides the run.
	}
	decl := requestDeclaration(ch)
	if m := run.Live.MCP; m != nil {
		if m.Kind != "result" || m.Faulted || m.NamelessEntry {
			return Result{}
		}
		if family == "mcp" && (ch.Preimage["probe"] == "start" || ch.Preimage["probe"] == "listing") {
			decl = plan.Object{"calls": object(object(ch.Subject["live"])["mcp"])["calls_per_start"]}
		}
		inv := object(ch.Preimage["invocation"])
		if decl["invalid_arguments"] != nil && strictjson.EqualJSON(decl["invalid_arguments"], inv["arguments"]) {
			return Result{}
		}
	} else {
		// Success belongs to the command, not to this check's expected exit.
		own := ch
		pre := plan.Object{}
		for k, v := range ch.Preimage {
			pre[k] = v
		}
		pre["predicate"], pre["probe"], pre["parameters"] = nil, nil, nil
		pre["words"] = object(pre["invocation"])["words"]
		if pre["words"] == nil {
			pre["words"] = ch.Preimage["words"]
		}
		own.Preimage = pre
		if !acceptedCode(own, run.End.Code) {
			return Result{}
		}
	}
	n, err := strconv.Atoi(stringNumber(object(decl["calls"])["min"]))
	if err != nil || n == 0 {
		return Result{}
	}
	count := 0
	for _, x := range run.Live.Exchanges {
		if x.Refusal != "" {
			continue
		}
		if x.Class != "answered" {
			return Result{}
		}
		if isCall(x) {
			count++
		}
	}
	if count < n {
		return Result{Outcome: NotObserved, Reason: "network_unverifiable", Cause: "bypass", Level: 7}
	}
	return Result{}
}

// These are step 21 conditions, rather than the predicates and empty sizes
// also decided by the family functions. Reuse their observations before a
// step 23 shortfall can hide a condition that already prevented measurement.
func liveShortfallCondition(ch plan.Check, c observe.Controls, e Evidence) Result {
	r := liveLevel8(ch, c, e)
	switch r.Cause {
	case "runs_not_comparable", "remote_data_changed", "data_fit_in_read", "mcp_input_required", "result_cut", "unbudgeted_error", "unbudgeted_truncated", "budget_fits", "budget_diverged", "stimulus_status", "fault_not_served", "fallback_unverifiable", "sync_ended", "fallback_not_taken":
		return r
	}
	return Result{}
}
