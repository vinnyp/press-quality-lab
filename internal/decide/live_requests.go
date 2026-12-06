package decide

import (
	"net/url"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func requestPredicate(ch plan.Check) bool {
	return ch.Preimage["predicate"] == "request_equals" || ch.Preimage["predicate"] == "request_sequence"
}

func requestChains(xs []observe.Exchange) [][]observe.Exchange {
	var chains [][]observe.Exchange
	for _, x := range xs {
		if x.Refusal != "" {
			continue
		}
		if len(chains) == 0 || chains[len(chains)-1][0].Position != x.Position {
			chains = append(chains, nil)
		}
		chains[len(chains)-1] = append(chains[len(chains)-1], x)
	}
	return chains
}
func exchangeFailure(chain []observe.Exchange) (observe.Exchange, string) {
	for i, x := range chain {
		if x.Class != "remote-failed" && x.Class != "remote-refused" {
			continue
		}
		cleared := false
		for _, next := range chain[i+1:] {
			cleared = cleared || next.Class == "answered"
		}
		if !cleared {
			cause := "remote_failed"
			if x.Class == "remote-refused" {
				cause = "remote_refused"
				if x.Cause == "derived_credential_refused" {
					cause = x.Cause
				}
			}
			return x, cause
		}
	}
	return observe.Exchange{}, ""
}
func requestDeclaration(ch plan.Check) plan.Object {
	inv := object(ch.Preimage["invocation"])
	live := object(ch.Subject["live"])
	if tool := inv["tool"]; tool != nil {
		for _, v := range array(object(live["mcp"])["tools"]) {
			c := object(v)
			if c["name"] == tool {
				return c
			}
		}
	}
	var selected plan.Object
	words := array(inv["words"])
	longest := -1
	for _, v := range array(live["commands"]) {
		c := object(v)
		prefix := array(c["words"])
		if len(prefix) <= len(words) && len(prefix) > longest && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
			selected = c
			longest = len(prefix)
		}
	}
	return selected
}
func assertionParts(ch plan.Check) strictjson.Array {
	parts := append(strictjson.Array{}, array(liveVolatile(ch)["request"])...)
	for _, v := range array(object(ch.Subject["live"])["credentials"]) {
		c := object(v)
		loc := object(c["request"])
		if loc == nil {
			loc = object(c["location"])
		}
		if loc["query"] != nil {
			parts = append(parts, plan.Object{"query": loc["query"]})
		}
	}
	return parts
}
func assertionCheck(ch plan.Check) plan.Check {
	pre := plan.Object{}
	for k, v := range ch.Preimage {
		pre[k] = v
	}
	pre["volatile"] = plan.Array{plan.Object{"invocation": pre["invocation"], "request": assertionParts(ch)}}
	ch.Preimage = pre
	return ch
}

// requestAssertion applies QL46's order. A positive through value asks only
// whether this assertion pins the prefix through an answered 4xx position.
func requestAssertion(ch plan.Check, run observe.Run, e Evidence, through int) Result {
	ch = assertionCheck(ch)
	literal := object(object(ch.Preimage["expected"])["literal"])
	listed := array(literal["requests"])
	paging := object(literal["paging"])
	equals := ch.Preimage["predicate"] == "request_equals"
	position := 0
	if equals {
		var err error
		position, err = strconv.Atoi(stringNumber(literal["position"]))
		if err != nil {
			panic(err)
		}
		listed = plan.Array{literal}
	}
	red := func() Result { return Result{Outcome: "not_held", FailureKind: "predicate", Level: 7} }
	marker := object(requestDeclaration(ch)["end_marker"])
	ended, matched := false, false
	var previous observe.Exchange
	chains := requestChains(run.Live.Exchanges)
	for i, chain := range chains {
		first, last := chain[0], chain[len(chain)-1]
		if through > 0 && first.Position > through {
			break
		}
		if ended && !equals {
			if through > 0 {
				return red()
			}
			return red()
		}
		var expected plan.Object
		compare := !equals || first.Position == position
		if compare {
			if equals {
				expected = literal
			} else if i < len(listed) {
				expected = object(listed[i])
			} else if paging != nil && len(listed) > 0 && previous.Class == "answered" && previous.Status >= 200 && previous.Status < 300 {
				if offOriginLink(ch, previous, paging) {
					return syncCovered(ch, e, previous, "bypass")
				}
				expected = syncNextRequest(ch, object(listed[len(listed)-1]), paging, previous, i-len(listed)+1)
			}
			if expected == nil || !syncRequestMatches(ch, first, expected) {
				return red()
			}
			matched = true
		}
		if x, cause := exchangeFailure(chain); cause != "" {
			return syncCovered(ch, e, x, cause)
		}
		if last.Class == "answered" && last.Status >= 400 && last.Status < 500 && last.Status != 401 && last.Status != 403 {
			if through > 0 && matched {
				return Result{Outcome: "held", Level: 7}
			}
			if compare || !equals || position <= first.Position {
				return syncCovered(ch, e, last, "remote_state_differs")
			}
		}
		if !equals && paging != nil && last.Class == "answered" && last.Status >= 300 && last.Status < 400 && last.Location != "" {
			u, err := url.Parse(last.Location)
			if err == nil && u.IsAbs() && u.Scheme+"://"+u.Host != object(ch.Subject["live"])["origin"] {
				return syncCovered(ch, e, last, "bypass")
			}
		}
		if equals {
			ended = matched
		} else if i+1 >= len(listed) && last.Class == "answered" && last.Status >= 200 && last.Status < 300 {
			if offOriginLink(ch, last, paging) {
				return syncCovered(ch, e, last, "bypass")
			}
			ended = paging == nil || marker != nil && syncPartMatches(last.ResponseBody, marker)
			if paging != nil {
				if n, ok := paging["limit"].(strictjson.Number); ok {
					limit, err := strconv.Atoi(string(n))
					if err != nil {
						panic(err)
					}
					ended = ended || i+1 >= limit
				}
				if paging["kind"] == "cursor" || paging["kind"] == "link" {
					_, found := syncPagingValue(last.ResponseBody, paging["part"])
					ended = ended || !found
				}
			}
		}
		previous = last
	}
	if through > 0 {
		if matched && (equals && position <= through || !equals) {
			return Result{Outcome: "held", Level: 7}
		}
		return red()
	}
	if !ended {
		return red()
	}
	return Result{}
}

func stepRequestAssertions(ch plan.Check) []plan.Check {
	var result []plan.Check
	for _, books := range []strictjson.Array{array(ch.Subject["runbooks"]), array(object(ch.Subject["live"])["runbooks"])} {
		for _, v := range books {
			book := object(v)
			if book["name"] != ch.Preimage["runbook"] {
				continue
			}
			for _, v := range array(book["steps"]) {
				step := object(v)
				if step["name"] != ch.Preimage["step"] {
					continue
				}
				for _, v := range array(step["checks"]) {
					c := object(v)
					own := ch
					pre := plan.Object{}
					for k, v := range ch.Preimage {
						pre[k] = v
					}
					pre["predicate"], pre["expected"] = c["predicate"], c["expected"]
					own.Preimage = pre
					if requestPredicate(own) {
						result = append(result, own)
					}
				}
			}
		}
	}
	return result
}
func asserted4xx(ch plan.Check, run observe.Run, e Evidence, x observe.Exchange) bool {
	successful, known := ch.Preimage["coverage_expects_success"].(bool)
	if !known {
		successful = expectsSuccessfulStep(ch, e)
	}
	if !successful {
		return false
	}
	for _, pin := range stepRequestAssertions(ch) {
		if requestAssertion(pin, run, e, x.Position).Outcome == "held" {
			return true
		}
	}
	return false
}

func offOriginLink(ch plan.Check, previous observe.Exchange, paging plan.Object) bool {
	if paging["kind"] != "link" {
		return false
	}
	value, ok := syncPagingValue(previous.ResponseBody, paging["part"])
	if !ok {
		return false
	}
	live := object(ch.Subject["live"])
	origin, ok := live["origin"].(string)
	if !ok {
		return false
	}
	basePath, ok := live["base_path"].(string)
	if !ok {
		return false
	}
	base, err := url.Parse(origin + strings.TrimSuffix(basePath, "/") + "/" + strings.TrimPrefix(previous.Path, "/"))
	if err != nil {
		return false
	}
	ref, err := url.Parse(value)
	if err != nil {
		return false
	}
	u := base.ResolveReference(ref)
	return u.Scheme+"://"+u.Host != origin || !strings.HasPrefix(u.EscapedPath(), strings.TrimSuffix(basePath, "/")+"/")
}

func expectsSuccessfulStep(ch plan.Check, e Evidence) bool {
	inv := object(ch.Preimage["invocation"])
	success := plan.Array{strictjson.Number("0")}
	if inv["tool"] == nil {
		words := array(inv["words"])
		longest := -1
		for _, v := range array(ch.Subject["commands"]) {
			c := object(v)
			prefix := array(c["words"])
			if len(prefix) <= len(words) && len(prefix) > longest && strictjson.EqualJSON(prefix, words[:len(prefix)]) {
				longest = len(prefix)
				if c["exit_codes"] != nil {
					success = array(c["exit_codes"])
				}
			}
		}
	}
	accepted := array(object(ch.Preimage["parameters"])["exit_codes"])
	if ch.Preimage["predicate"] == "exit_code" {
		if comp := object(object(ch.Preimage["expected"])["computation"]); comp != nil {
			ready := false
			for _, inv := range e.Invocations {
				if inv.Key["runbook"] == ch.Preimage["runbook"] && inv.Key["step"] == ch.Preimage["step"] && strictjson.EqualJSON(inv.Key["computation"], comp["argv"]) && inv.Run.Details.Printed != nil {
					ready = true
				}
			}
			// A computation with no value establishes no accepted success code.
			if !ready {
				return false
			}
		}
		accepted = plan.Array{Expected(ch, e)}
	}
	if accepted == nil {
		if inv["tool"] != nil {
			accepted = plan.Array{strictjson.Number("0")}
		} else {
			accepted = success
		}
	}
	for _, code := range accepted {
		found := false
		for _, allowed := range success {
			found = found || strictjson.EqualJSON(code, allowed)
		}
		if !found {
			return false
		}
	}
	return len(accepted) > 0
}
