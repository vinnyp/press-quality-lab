package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
<<<<<<< HEAD
	"reflect"
	"sort"
=======
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
>>>>>>> wip/u16afix
)

func liveLevel1(ch plan.Check, _ observe.Controls, e Evidence) Result {
	if ch.Preimage["family"] == "key_leak" && e.KeyLeak != nil && e.KeyLeak.Found {
		return Result{Outcome: "not_held", FailureKind: "predicate", Level: 1}
	}
	return Result{}
}

func liveLevel5(ch plan.Check, _ observe.Controls, e Evidence) Result {
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] != "run" && ch.Preimage["probe"] != "enumeration" {
		for _, inv := range e.Captures {
			if inv.Key["computation"] != nil && inv.Run.CopyChanged {
				return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 5}
			}
		}
	}

	// QL21: each copy use supplies its own approved-digest check. No grade-wide
	// confinement/private-copy control decides an invocation that did not run.
	return level5(ch, observe.Controls{PrivateCopyUnchanged: true}, e)
}

func liveLevel7(ch plan.Check, c observe.Controls, e Evidence) Result {
	if ch.Preimage["family"] == "key_leak" {
		if e.KeyLeak != nil && e.KeyLeak.RelayFault {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "relay_fault", Level: 7}
		}
		if e.RecordingBound || e.KeyLeak != nil && e.KeyLeak.RecordingBound {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "recording_bound", Level: 7}
		}
		return Result{}
	}
	if e.RecordingBound {
		for _, inv := range e.Invocations {
			if inv.Run.Live != nil && inv.Run.Live.RelayFault {
				return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "relay_fault", Level: 7}
			}
		}
		return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "recording_bound", Level: 7}
	}
	if ch.Preimage["probe"] == "discovery" {
		if e.Discovery == nil {
			panic(&plan.Fault{Rule: "QO7", Cause: "discovery check lacks discovery facts"})
		}
		return e.Discovery.invocationResult(ch, c)
	}
	var best Result
	priority := 100
	bestOrder := len(e.Captures) + len(e.Invocations) + 1
	for _, inv := range e.Invocations {
		if inv.Key["computation"] != nil {
			continue
		}
		own := ch
		if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] != "run" {
			own.Preimage = plan.Object{}
			for k, v := range ch.Preimage {
				own.Preimage[k] = v
			}
			own.Preimage["words"] = inv.Key["words"]
		}
		if ch.Preimage["family"] == "mcp" && inv.Key["kind"] == "tool_call" {
			pre := plan.Object{}
			for k, v := range own.Preimage {
				pre[k] = v
			}
			pre["invocation"] = plan.Object{"tool": inv.Key["tool"], "arguments": inv.Key["arguments"]}
			own.Preimage = pre
		}
		start := ch.Preimage["family"] == nil && inv.Key["kind"] == "server_start"
		if start {
			own.Preimage = plan.Object{}
			for k, v := range ch.Preimage {
				own.Preimage[k] = v
			}
			own.Preimage["family"], own.Preimage["probe"] = "mcp", "start"
			// The start carries handshake and exchange facts, not the tool
			// step's request assertion or its computed accepted exit code.
			own.Preimage["predicate"], own.Preimage["expected"] = nil, nil
		}
		if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "forced_budget" {
			pre := plan.Object{}
			for k, v := range own.Preimage {
				pre[k] = v
			}
			pre["budgeted_call"] = object(inv.Key["start"])["occurrence"] == strictjson.Number(strconv.Itoa(plan.MCPBudgetedStartOccurrence))
			own.Preimage = pre
		}
		r, step := liveInvocationDecisionFor(own, inv, e)
		if start && (step == 0 || step > 21) {
			result := mcpResult(own, Evidence{Invocations: []observe.Invocation{inv}})
			if result.Outcome != "held" {
				r, step = result, 21
			}
		}
		if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] != "run" && inv.Key["family"] == "sync" && inv.Key["computation"] == nil && inv.Key["kind"] != "enumeration" && inv.Run.Live != nil && hasStoreExchange(inv.Run.Live.Exchanges) && (step == 0 || step > 10) {
			r = Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "store_not_read_alone", Level: 7}
			step = 10
		}
		if order := liveInvocationOrder(ch, inv, e); r.Level != 0 && (step < priority || step == priority && order < bestOrder) {
			best, priority, bestOrder = invocationCause(own, inv, r), step, order
		}
	}
	for _, inv := range append(computationReads(ch, e), comparedInvocations(ch, e)...) {
		if r, step := readExchangeDecision(ch, inv, e); r.Level != 0 {
			order := liveInvocationOrder(ch, inv, e)
			if step < priority || step == priority && order < bestOrder {
				best, priority, bestOrder = r, step, order
			}
		}
	}
	if priority > 21 && ch.Preimage["family"] == nil && object(ch.Preimage["parameters"])["compares"] != nil {
		if r := liveAuthoredComparison(ch, e); r.Level != 0 {
			r.Level = 7
			return r
		}
	}
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] != "run" && priority >= 21 {
		if result := syncEnumerationPrecondition(ch, e); result.Level != 0 {
			return result
		}
	}
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "completeness" && priority >= 22 {
		if result := syncCompletenessMarker(ch, e); result.Level != 0 {
			return result
		}
	}
<<<<<<< HEAD
	if priority == 23 && ch.Preimage["family"] != nil {
		// Generated families decide their step 21 conditions before shortfall.
		// Authored conditions were decided above and in liveInvocationDecision;
		// their predicate requires a step run that start-only evidence lacks.
		if condition := liveShortfallCondition(ch, c, e); condition.Level != 0 {
			return condition
=======
	if ch.Preimage["family"] == nil {
		if result := liveAuthoredEndPredicate(ch, e); result.Level != 0 {
			step := 22
			if result.Cause == "data_fit_in_read" {
				step = 21
			}
			if step < priority {
				result.Level = 7
				return result
			}
>>>>>>> wip/u16afix
		}
	}
	return best
}

func liveInvocationOutcome(ch plan.Check, run observe.Run, e Evidence) Result {
	r, _ := liveInvocationDecision(ch, run, e)
	return r
}

func liveInvocationDecision(ch plan.Check, run observe.Run, e Evidence) (Result, int) {
	if run.Live == nil {
		panic(&plan.Fault{Rule: "QL8", Cause: "live invocation lacks final facts"})
	}
	if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "start" && run.Live.MCP != nil && run.Live.MCP.Start != nil {
		facts := *run.Live
		facts.MCP = facts.MCP.Start
		run.Live = &facts
	}
	validateLiveFacts(run.Live)
	facts := *run.Live
	facts.Exchanges = orderedLiveExchanges(facts.Exchanges)
	run.Live = &facts
	t := run.Live.Timing
	for _, x := range run.Live.Exchanges {
		t.RemoteFailed = t.RemoteFailed || x.Class == "remote-failed"
	}
	unobserved := func(reason Reason, cause string) Result {
		return Result{Outcome: NotObserved, Reason: reason, Cause: cause, Level: 7}
	}
	if run.Live.RelayFault {
		return unobserved("harness_fault", "relay_fault"), 8
	}
	if run.Live.Unattributed {
		return unobserved("network_unverifiable", "unattributed_exchange"), 10
	}
	for _, x := range run.Live.Exchanges {
		if x.Refusal == "QL29" {
			return unobserved("network_unverifiable", "relay_refused_request"), 10
		}
	}
	for _, x := range run.Live.Exchanges {
		if x.Class == "foreign" {
			return unobserved("precondition_unmet", "foreign_credential"), 11
		}
	}
	if run.Live.ExchangeBound {
		return unobserved("harness_fault", "exchange_bound"), 12
	}
	if run.Live.RecordingBound {
		return unobserved("harness_fault", "recording_bound"), 12
	}
	// QL42 steps 13 and 16 precede crashes and accepted exit codes.
	if t.AtCeiling && t.Deadline > t.Budget && t.Ceiling > 0 && t.Elapsed >= t.Ceiling {
		cause := "remote_slow"
		exceeded := t.CallsExceeded
		if maximum, ok := declaredMaximum(ch); ok {
			count := 0
			for _, x := range run.Live.Exchanges {
				if isCall(x) {
					count++
				}
			}
			exceeded = count > maximum
		}
		if exceeded {
			cause = "calls_exceeded"
		}
		return unobserved("precondition_unmet", cause), 13
	}
	for _, x := range run.Live.Exchanges {
		if x.Class == "unmatched" {
			return unobserved("input_missing", "not_recorded"), 14
		}
	}
	for _, x := range run.Live.Exchanges {
		if redirectBypass(ch, x) {
			return unobserved("network_unverifiable", "bypass"), 15
		}
	}
	if r := outputKeySignal(ch, run, e); r.Level != 0 {
		return r, 15
	}
	recovering := false
	if ch.Preimage["probe"] == "recovers" && len(e.Invocations) > 0 {
		first := e.Invocations[0].Run.Live
		recovering = first != nil && first.MCP != nil && !first.MCP.ServerEnded
	}
<<<<<<< HEAD
=======
	if m := run.Live.MCP; m != nil && (m.ServerEnded && !recovering || m.Crashed && ch.Preimage["budgeted_call"] == true) {
		return unobserved("precondition_unmet", "mcp_server_ended"), 16
	}
>>>>>>> wip/u16afix
	if run.Live.CouldNotStart {
		return unobserved("could_not_start", ""), 16
	}
	if m := run.Live.MCP; m != nil && (m.ServerEnded && !recovering) {
		return unobserved("precondition_unmet", "mcp_server_ended"), 16
	}
	if (t.OverBudget || t.AtCeiling) && t.Deadline > 0 && t.Elapsed >= t.Deadline {
		if t.RemoteFailed {
			return unobserved("precondition_unmet", "remote_slow"), 16
		}
		if !t.KnownFastWithin {
			return unobserved("harness_fault", "host_slow"), 16
		}
		// A red budget outcome is step 20, after covered exchanges.
	}
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" {
		if r := syncRunSequence(ch, run, e); r.Level != 0 {
			return r, 17
		}
		// A completed pinned sequence already decided coverage in its own order.
		if object(object(ch.Preimage["parameters"])["requests"]) != nil {
			copyFacts := *run.Live
			copyFacts.Exchanges = nil
			run.Live = &copyFacts
		}
	}
	if requestPredicate(ch) {
		if r := requestAssertion(ch, run, e, 0); r.Level != 0 {
			return r, 18
		}
		copyFacts := *run.Live
		copyFacts.Exchanges = nil
		run.Live = &copyFacts
	}
	// QL37, QL42 step 19: an answered retry clears the failure in its
	// request chain. A separate request at another position does not.
	for i, x := range run.Live.Exchanges {
<<<<<<< HEAD
		last := i+1 == len(run.Live.Exchanges) || run.Live.Exchanges[i+1].Position != x.Position
		if last && pagedRedirectCovered(ch, run, e, x) {
=======
		last := true
		for _, next := range run.Live.Exchanges[i+1:] {
			if next.Position == x.Position && next.Refusal == "" {
				last = false
				break
			}
		}
		if last && assertedRedirect(ch, x) {
>>>>>>> wip/u16afix
			return syncCovered(ch, e, x, "bypass"), 19
		}
		if x.Class == "answered" && x.Status >= 400 && x.Status < 500 && x.Status != 401 && x.Status != 403 && asserted4xx(ch, run, e, x) {
			return syncCovered(ch, e, x, "remote_state_differs"), 19
		}
		if x.Class != "remote-failed" && x.Class != "remote-refused" {
			continue
		}
		cleared := false
		for _, next := range run.Live.Exchanges[i+1:] {
			if next.Position == x.Position && next.Class == "answered" {
				cleared = true
				break
			}
		}
		if !cleared {
			cause := "remote_failed"
			if x.Class == "remote-refused" {
				cause = "remote_refused"
				if x.Cause == "derived_credential_refused" {
					cause = x.Cause
				}
			}
			return unobserved("precondition_unmet", cause), 19
		}
	}
	if ch.Preimage["read_exchanges_only"] == true {
		return Result{}, 0
	}
	if (t.OverBudget || t.AtCeiling) && t.Deadline > 0 && t.Elapsed >= t.Deadline {
		return Result{Outcome: "not_held", FailureKind: "over_budget", Level: 7}, 20
	}
	if observe.LiveEngineEnded(run.End, t) || run.End.EngineKilled && (run.End.Signal == 9 || run.End.SignalName == "SIGKILL") {
		return unobserved("harness_fault", ""), 20
	}
	if m := run.Live.MCP; m != nil && (m.Crashed || m.ServerEnded && recovering) {
		return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}, 20
	}
	if run.End.Signal != 0 || run.End.SignalName != "" {
		return Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}, 20
	}
	if ch.Preimage["family"] == "error_path" {
		cause, _, _ := errorPathState(ch, run)
		if cause != "" {
			return unobserved("precondition_unmet", cause), 21
		}
		arm := ch.Preimage["probe"]
		if (arm == "key_unset" || arm == "canary_bad_key") && errorPathSuccess(ch, run.End.Code) {
			return Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}, 24
		}
		return Result{}, 0
	}
	if ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" {
		if result := sourceLabelSyncCondition(ch, e); result.Level != 0 {
			return result, 21
		}
		if !acceptedCode(ch, run.End.Code) {
			return unobserved("precondition_unmet", "fallback_not_taken"), 21
		}
	}
	if m := run.Live.MCP; m != nil && ch.Preimage["family"] == nil {
		if m.InputRequired && !requestPredicate(ch) {
			return unobserved("precondition_unmet", "mcp_input_required"), 21
		}
		if m.Cut && !requestPredicate(ch) {
			return unobserved("harness_fault", "result_cut"), 21
		}
		if m.Faulted && !requestPredicate(ch) {
			return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}, 21
		}
	}
	if ch.Preimage["family"] == nil {
		if marker := liveAuthoredMarker(ch, e); marker.Level != 0 {
			return marker, 22
		}
	}
	if shortfall := liveShortfall(ch, run); shortfall.Level != 0 {
		return shortfall, 23
	}
	if m := run.Live.MCP; m != nil && ch.Preimage["family"] == nil {
		code := 0
		if m.Kind == "rpc_error" || m.Kind == "error_result" {
			code = 1
		}
		if !acceptedCodeWithEvidence(ch, code, e) {
			return Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}, 24
		}
	}
	if run.Live.MCP == nil && ch.Preimage["family"] != "determinism" && !acceptedCodeWithEvidence(ch, run.End.Code, e) {
		return Result{Outcome: "not_held", FailureKind: "wrong_exit", Level: 7}, 24
	}
	return Result{}, 0
}

// CommonCheck supplies the existing families' decision context without changing
// their live preimages or identities. Offline checks are returned unchanged.
func CommonCheck(ch plan.Check) plan.Check {
	if !ch.Mode.IsLive() {
		return ch
	}
	pre := plan.Object{}
	for k, v := range ch.Preimage {
		pre[k] = v
	}
	switch pre["family"] {
	case "discovery", "bare", "byte_bound", "exit_codes", "store_unchanged":
		pre["probe"] = pre["family"]
	}
	if pre["family"] == "sync" && pre["probe"] == "run" {
		pre["words"] = object(pre["parameters"])["command"]
	}
	if inv := object(pre["invocation"]); inv != nil {
		pre["words"] = inv["words"]
	}
	ch.Preimage = pre
	return ch
}

func validateLiveFacts(f *observe.LiveFacts) {
	if f.Timing.Budget <= 0 {
		panic(&plan.Fault{Rule: "QL8", Cause: "live invocation budget is not positive"})
	}
	for _, x := range f.Exchanges {
		if x.Refusal != "" && x.Class != "" {
			panic(&plan.Fault{Rule: "QL8", Cause: "refusal record carries an exchange class"})
		}
	}
}

func hasStoreExchange(xs []observe.Exchange) bool {
	for _, x := range xs {
		if x.Refusal == "" {
			return true
		}
	}
	return false
}

<<<<<<< HEAD
// RunbookServerMayCall asks only whether the server can take its first call.
// QL43 still sends it when the start's exchanges already decide its checks.
func RunbookServerMayCall(_ plan.Check, _ observe.Controls, e Evidence) bool {
	for _, inv := range e.Invocations {
		if inv.Key["kind"] != "server_start" {
			continue
		}
=======
// RunbookServerMayCall asks whether the server can receive its first call.
// Covered exchanges, bounds, ceilings and shortfalls decide checks, not sends.
func RunbookServerMayCall(_ plan.Check, _ observe.Controls, e Evidence) bool {
	for _, inv := range e.Invocations {
>>>>>>> wip/u16afix
		if inv.Run.CopyChanged {
			return false
		}
		f := inv.Run.Live
<<<<<<< HEAD
		if f == nil || f.CouldNotStart || f.MCP == nil {
			return false
		}
		m := f.MCP
		if m.Start != nil {
			m = m.Start
		}
		if m.Kind != "result" || m.Faulted || m.Cut || m.InputRequired || m.ServerEnded || f.MCP.ServerEnded {
=======
		if f == nil || f.CouldNotStart || f.MCP == nil || f.MCP.Faulted || f.MCP.ServerEnded || f.MCP.Crashed {
>>>>>>> wip/u16afix
			return false
		}
	}
	return true
}

<<<<<<< HEAD
// Relay faults are step 8, before any step 9 computation failure.
func liveLevel6(ch plan.Check, c observe.Controls, e Evidence) Result {
	for _, inv := range append(append(append([]observe.Invocation{}, e.Invocations...), computationReads(ch, e)...), comparedInvocations(ch, e)...) {
		if inv.Run.Live != nil && inv.Run.Live.RelayFault {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "relay_fault", Level: 7}
		}
	}
	if ch.Preimage["family"] == "key_leak" && e.KeyLeak != nil && e.KeyLeak.RelayFault {
		return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "relay_fault", Level: 7}
	}
	return level6(ch, c, e)
}

// Captures precede the current step. A declared runbook order also orders
// compared steps, whose comparison declaration need not be chronological.
func liveInvocationOrder(ch plan.Check, inv observe.Invocation, e Evidence) int {
	book, step := authoredInvocationStep(ch, inv.Key)
	for _, books := range []any{ch.Subject["runbooks"], object(ch.Subject["live"])["runbooks"]} {
		for _, v := range array(books) {
			b := object(v)
			if b["name"] != book {
				continue
			}
			for i, v := range array(b["steps"]) {
				if object(v)["name"] == step {
					return i
				}
			}
		}
	}
	for i, other := range append(append([]observe.Invocation{}, e.Captures...), e.Invocations...) {
		if reflect.DeepEqual(other.Key, inv.Key) {
			return i
		}
	}
	return len(e.Captures) + len(e.Invocations)
}

// QL37 orders covered exchanges by position and then chain ordinal. Work on a
// copy: evidence retains the relay's report order for other readers.
func orderedLiveExchanges(xs []observe.Exchange) []observe.Exchange {
	ordered := append([]observe.Exchange(nil), xs...)
	sort.SliceStable(ordered, func(i, j int) bool {
		if ordered[i].Position != ordered[j].Position {
			return ordered[i].Position < ordered[j].Position
		}
		return ordered[i].Ordinal < ordered[j].Ordinal
	})
	return ordered
=======
func liveInvocationDecisionFor(ch plan.Check, inv observe.Invocation, e Evidence) (Result, int) {
	e.exchangeKey = inv.Key
	return liveInvocationDecision(ch, inv.Run, e)
>>>>>>> wip/u16afix
}
