package decide

import (
	"bytes"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// invocationCheck selects the declaration and assertion belonging to the step
// that sent these requests. Acceptance still belongs to the reading check.
func invocationCheck(ch plan.Check, inv observe.Invocation) plan.Check {
	book, step := authoredInvocationStep(ch, inv.Key)
	pre := plan.Object{}
	for k, v := range ch.Preimage {
		pre[k] = v
	}
	pre["runbook"], pre["step"] = book, step
	for _, books := range []any{ch.Subject["runbooks"], object(ch.Subject["live"])["runbooks"]} {
		for _, v := range array(books) {
			b := object(v)
			if b["name"] != book {
				continue
			}
			for _, v := range array(b["steps"]) {
				s := object(v)
				if s["name"] != step {
					continue
				}
				call := object(s["call"])
				if call == nil {
					call = plan.Object{"words": s["words"]}
				}
				pre["invocation"] = call
			}
		}
	}
	ch.Preimage = pre
	if vol := object(requestDeclaration(ch)["volatile"]); vol != nil {
		pre["volatile"] = plan.Array{plan.Object{"invocation": pre["invocation"], "request": vol["request"], "response": vol["response"], "output": vol["output"]}}
	}
	return ch
}

func comparedInvocations(ch plan.Check, e Evidence) []observe.Invocation {
	names := array(object(object(ch.Preimage["parameters"])["compares"])["steps"])
	var result []observe.Invocation
	for _, name := range names {
		for _, inv := range append(append([]observe.Invocation{}, e.Captures...), e.Invocations...) {
			book, step := authoredInvocationStep(ch, inv.Key)
			if inv.Key["computation"] == nil && inv.Key["kind"] != "server_start" && book == ch.Preimage["runbook"] && step == name {
				result = append(result, inv)
				break
			}
		}
	}
	return result
}

func liveAuthoredComparison(ch plan.Check, e Evidence) Result {
	compared := comparedInvocations(ch, e)
	var size *int64
	if object(ch.Preimage["parameters"])["compares"] != nil {
		if len(compared) != 2 {
			return comparisonFault("runs_not_comparable")
		}
		var sizes [2]int64
		var chains [2][][]observe.Exchange
		for i, inv := range compared {
			own := invocationCheck(ch, inv)
			parts := liveVolatile(own)
			if inv.Run.Live == nil {
				return comparisonFault("runs_not_comparable")
			}
			chains[i] = requestChains(inv.Run.Live.Exchanges)
			if strings.HasPrefix(stringValue(ch.Preimage["predicate"]), "stdout_") || ch.Preimage["predicate"] == "json_path_equals" || ch.Preimage["predicate"] == "row_count" {
				_, sizes[i] = comparisonBody(inv.Run.Stdout, array(parts["output"]), true)
			} else {
				for _, chain := range chains[i] {
					for _, x := range chain {
						_, n := comparisonBody(x.ResponseBody, array(parts["response"]), false)
						sizes[i] += n
					}
				}
			}
		}
		if len(chains[0]) != len(chains[1]) {
			return comparisonFault("runs_not_comparable")
		}
		for i, a := range chains[0] {
			b := chains[1][i]
			// Each command's volatile request parts are removed on its own side.
			left, right := invocationCheck(ch, compared[0]), invocationCheck(ch, compared[1])
			ar, br := a[0], b[0]
			if !equalRequestParts(ar, br, assertionParts(left), assertionParts(right)) {
				return comparisonFault("runs_not_comparable")
			}
			last := func(xs []observe.Exchange) *observe.Exchange {
				for j := len(xs) - 1; j >= 0; j-- {
					if xs[j].Class == "answered" {
						return &xs[j]
					}
				}
				return nil
			}
			x, y := last(a), last(b)
			if x == nil || y == nil {
				return comparisonFault("runs_not_comparable")
			}
			xb, _ := comparisonBody(x.ResponseBody, array(liveVolatile(left)["response"]), false)
			yb, _ := comparisonBody(y.ResponseBody, array(liveVolatile(right)["response"]), false)
			if x.Status != y.Status || !bytes.Equal(xb, yb) {
				return comparisonFault("remote_data_changed")
			}
		}
		if strings.HasPrefix(stringValue(ch.Preimage["predicate"]), "stdout_") || ch.Preimage["predicate"] == "json_path_equals" || ch.Preimage["predicate"] == "row_count" {
			for _, inv := range compared {
				if inv.Run.StdoutCut {
					return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
				}
			}
		}
		n := min(sizes[0], sizes[1])
		size = &n
	}
	return Result{TargetSize: size}
}

func liveAuthoredPredicate(ch plan.Check, c observe.Controls, e Evidence) Result {
	comparison := liveAuthoredComparison(ch, e)
	if comparison.Level != 0 {
		return comparison
	}
	size := comparison.TargetSize
	r := level8(ch, c, e)
<<<<<<< HEAD
	if marker := liveAuthoredMarker(ch, e); marker.Level != 0 {
		return marker
	}
=======
	if marker := liveAuthoredEndPredicate(ch, e); marker.Level != 0 {
		return marker
	}

>>>>>>> wip/u16afix
	if size != nil {
		r.TargetSize = size
		if r.Outcome == "held" && *size == 0 {
			r.Outcome = NotObserved
			r.Reason = "empty_target"
			r.Cause = "empty_comparison"
		}
	}
	return r
}

<<<<<<< HEAD
// liveAuthoredMarker is step 22, before a minimum-call shortfall.
func liveAuthoredMarker(ch plan.Check, e Evidence) Result {
=======
func liveAuthoredEndPredicate(ch plan.Check, e Evidence) Result {
	r := Result{Level: 7}
>>>>>>> wip/u16afix
	if marker := object(requestDeclaration(ch)["end_marker"]); marker != nil && ch.Preimage["dimension"] == "completeness-signaling" {
		reads := array(object(ch.Preimage["expected"])["reads"])
		ownRead := false
		for _, name := range reads {
			ownRead = ownRead || name == ch.Preimage["step"]
		}
		if ownRead {
			var last *observe.Exchange
			var pinned plan.Object
			for _, pin := range stepRequestAssertions(ch) {
				if pin.Preimage["predicate"] == "request_sequence" && object(object(object(pin.Preimage["expected"])["literal"])["paging"]) != nil {
					pinned = object(object(pin.Preimage["expected"])["literal"])
				}
			}
			for _, inv := range e.Invocations {
				if inv.Key["computation"] != nil || inv.Key["kind"] == "server_start" || inv.Run.Live == nil {
					continue
				}
				for i, chain := range requestChains(inv.Run.Live.Exchanges) {
					x := chain[len(chain)-1]
					if pinned == nil {
						if x.Class == "answered" && x.Status >= 200 && x.Status < 300 {
							last = &x
						}
						continue
					}
					last = &x
					if x.Class != "answered" || x.Status < 200 || x.Status >= 300 {
						break
					}
					if i+1 < len(array(pinned["requests"])) {
						continue
					}
					paging := object(pinned["paging"])
					ended := syncPartMatches(x.ResponseBody, marker)
					if n, ok := paging["limit"].(strictjson.Number); ok {
						limit, err := strconv.Atoi(string(n))
						ended = ended || err == nil && i+1 >= limit
					}
					if paging["kind"] == "cursor" || paging["kind"] == "link" {
						_, found := syncPagingValue(x.ResponseBody, paging["part"])
						ended = ended || !found
					}
					if ended {
						break
					}
				}
			}
			marked := last != nil && syncPartMatches(last.ResponseBody, marker)
			if last == nil {
				return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
			} else if object(ch.Preimage["parameters"])["expects_truncation"] == true {
				if marked {
					return comparisonFault("data_fit_in_read")
				}
			} else if !marked {
				return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
			}
		}
	}
<<<<<<< HEAD
=======
	if r.Outcome != "" {
		return r
	}
>>>>>>> wip/u16afix
	return Result{}
}
