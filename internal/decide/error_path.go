package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strconv"
)

func errorPathSuccess(ch plan.Check, code int) bool {
	codes := array(object(ch.Preimage["parameters"])["exit_codes"])
	if codes == nil {
		return code == 0
	}
	for _, c := range codes {
		if strictjson.EqualJSON(c, strictjson.Number(strconv.Itoa(code))) {
			return true
		}
	}
	return false
}

// errorPathState reads only the arm's stimulus and recovery, leaving remote
// failures, bounds and crashes to QL42's earlier steps.
func errorPathState(ch plan.Check, run observe.Run) (string, bool, bool) {
	arm := stringValue(ch.Preimage["probe"])
	xs := run.Live.Exchanges
	if arm == "canary_bad_key" {
		for _, x := range xs {
			if x.Class == "injected" && x.Canary && run.Live.CanaryFirst != nil {
				first := run.Live.CanaryFirst
				if first.Class == "answered" && (first.Status == 401 || first.Status == 403) {
					return "", false, false
				}
				return "stimulus_status", false, false
			}
		}

		for _, x := range xs {
			if x.Class != "injected" && x.Refusal == "" {
				if x.Class == "answered" && (x.Status == 401 || x.Status == 403) {
					return "", false, false
				}
				return "stimulus_status", false, false
			}
		}
		return "stimulus_status", false, false
	}
	recovered := false
	if arm == "injected_429" || arm == "injected_5xx" {
		status := 429
		if arm == "injected_5xx" {
			status = 503
		}
		found := false
		for i, x := range xs {
			if x.Class == "injected" && x.Status == status {
				found = true
				for _, next := range xs[i+1:] {
					if next.Class == "answered" && equalRequests(x, next, array(liveVolatile(ch)["request"])) {
						recovered = true
					}
				}
				break
			}
		}
		if !found {
			return "fault_not_served", false, false
		}
	}
	params := object(ch.Preimage["parameters"])
	fallback := arm == "closed_port" && params["network_down"] == "store"
	kind := "rate_limit"
	if arm == "injected_5xx" {
		kind = "server_error"
	}
	if arm == "injected_429" || arm == "injected_5xx" {
		for _, v := range array(params["fallback"]) {
			fallback = fallback || v == kind
		}
	}
	needsSource := errorPathSuccess(ch, run.End.Code) && !recovered && fallback
	prints := false
	command := plan.DeclaredCommand(ch.Subject, array(object(ch.Preimage["invocation"])["words"]))
	for _, v := range array(object(ch.Subject["live"])["commands"]) {
		c := object(v)
		if strictjson.EqualJSON(c["words"], command["words"]) {
			prints = c["prints_source"] == true
		}
	}
	if needsSource && (!prints || object(object(ch.Subject["live"])["source_field"]) == nil) {
		return "fallback_unverifiable", recovered, needsSource
	}
	return "", recovered, needsSource
}

func liveErrorPath(ch plan.Check, e Evidence) Result {
	if len(e.Invocations) != 1 {
		return comparisonFault("fault_not_served")
	}
	run := e.Invocations[0].Run
	cause, recovered, source := errorPathState(ch, run)
	if cause != "" {
		return comparisonFault(cause)
	}
	held := !errorPathSuccess(ch, run.End.Code) || recovered
	if source {
		if run.StdoutCut {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
		}
		field := object(object(ch.Subject["live"])["source_field"])
		value, ok := strictjson.Read(run.Stdout, strictjson.Bounds{Bytes: 8 << 20, Depth: 64, NumberChars: 1024, ExponentDigits: 6}, nil)
		if ok {
			value, ok = jsonPointer(value, stringValue(field["pointer"]))
		}
		held = ok && strictjson.EqualJSON(value, field["store"])
	}
	result := Result{Outcome: "held", Level: 8}
	if !held {
		result.Outcome = "not_held"
		result.FailureKind = "predicate"
	}
	return result
}
