package decide

import (
	"reflect"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func authoredInvocationStep(ch plan.Check, key observe.Key) (any, any) {
	if key["kind"] != "tool_call" {
		return key["runbook"], key["step"]
	}
	book := object(key["start"])["runbook"]
	for _, v := range array(object(ch.Subject["live"])["runbooks"]) {
		r := object(v)
		if r["name"] != book {
			continue
		}
		position := 0
		for _, v := range array(r["steps"]) {
			st := object(v)
			if object(st["call"])["tool"] == nil {
				continue
			}
			position++
			if strictjson.EqualJSON(key["position"], strictjson.Number(strconv.Itoa(position))) {
				return book, st["name"]
			}
		}
	}
	return book, nil
}

// computationReads keeps the runbook's invocation order and includes an own
// step only once when both the precondition and expected value read it.
func computationReads(ch plan.Check, e Evidence) []observe.Invocation {
	ex := object(ch.Preimage["expected"])
	names := append(append(strictjson.Array{}, array(ex["reads"])...), array(object(object(ex["precondition"])["computation"])["reads"])...)
	var result []observe.Invocation
	for _, inv := range append(append([]observe.Invocation{}, e.Captures...), e.Invocations...) {
		if inv.Key["computation"] != nil || inv.Key["kind"] == "server_start" {
			continue
		}
		book, step := authoredInvocationStep(ch, inv.Key)
		if book != ch.Preimage["runbook"] {
			continue
		}
		for _, name := range names {
			if step != name {
				continue
			}
			duplicate := false
			for _, existing := range result {
				duplicate = duplicate || reflect.DeepEqual(existing.Key, inv.Key)
			}
			if !duplicate {
				result = append(result, inv)
			}
			break
		}
	}
	return result
}

// Only exchange-level reasons propagate from steps read by a computation.
// Their crashes and exits belong to those steps' own checks (QA7).
func readExchangeDecision(ch plan.Check, inv observe.Invocation, e Evidence) (Result, int) {
	return readStepExchangeDecision(ch, inv, e, false)
}

func readStepExchangeDecision(ch plan.Check, inv observe.Invocation, e Evidence, compared bool) (Result, int) {
	own := invocationCheck(ch, inv)
	own.Preimage["coverage_expects_success"] = expectsSuccessfulStep(ch, e)
	own.Preimage["read_exchanges_only"] = true
	r, step := liveInvocationDecisionFor(own, inv, e)
	// A computation's feed contains exchanges only. Compared steps are the
	// check's own invocations, including requests refused before an exchange.
	if step == 8 || step == 10 && compared || step >= 11 && step <= 14 || step == 19 {
		return invocationCause(own, inv, r), step
	}
	return Result{}, 0
}

// LiveInvocationStep returns the authored runbook and step for a CLI or tool key.
func LiveInvocationStep(ch plan.Check, key observe.Key) (any, any) {
	return authoredInvocationStep(ch, key)
}

// ComputationExchanges selects only this computation's declared reads.
func ComputationExchanges(ch plan.Check, key observe.Key, e Evidence) []observe.Invocation {
	ex := object(ch.Preimage["expected"])
	names := array(ex["reads"])
	if !reflect.DeepEqual(object(ex["computation"])["argv"], key["computation"]) {
		names = array(object(object(ex["precondition"])["computation"])["reads"])
	}
	var result []observe.Invocation
	for _, inv := range computationReads(ch, e) {
		_, step := authoredInvocationStep(ch, inv.Key)
		for _, name := range names {
			if step == name {
				result = append(result, inv)
				break
			}
		}
	}
	return result
}
