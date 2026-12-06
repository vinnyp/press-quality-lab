package decide

import (
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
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
			return red()
		}
		if !equals && paging != nil && i >= len(listed) && i > 0 && (previous.Class != "answered" || previous.Status < 200 || previous.Status >= 300) {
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
			if expected == nil || !assertionRequestMatches(ch, first, expected, run.Live) {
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
			if through == 0 && (!equals || first.Position <= position) && asserted4xx(ch, run, e, last) {
				return syncCovered(ch, e, last, "remote_state_differs")
			}
		}
		if !equals && paging != nil && offOriginRedirect(ch, last) {
			return syncCovered(ch, e, last, "bypass")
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
	return syncLinkOutside(ch, previous, value)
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

// assertionRequestMatches prepares both sides as matching does, retaining raw
// path bytes and interpreting a non-JSON body as its literal text for QA9.
func assertionRequestMatches(ch plan.Check, actual observe.Exchange, expected plan.Object, facts *observe.LiveFacts) bool {
	replace := func(text string) string {
		if facts.RequestMasker != nil {
			text = facts.RequestMasker.ReplayText(text)
		}
		return livemask.ReplacePerGrade(text, facts.PerGrade)
	}
	var pointers []string
	for _, v := range assertionParts(ch) {
		if p, ok := object(v)["body"].(string); ok {
			pointers = append(pointers, p)
		}
	}
	prepare := func(raw []byte) []byte {
		raw = livemask.PrepareMatchingBody(raw, replace, pointers)
		if len(raw) == 0 {
			return []byte("null")
		}
		if _, ok := strictjson.Read(raw, syncJSONBounds(), nil); !ok {
			return strictjson.Write(string(raw))
		}
		return raw
	}
	actual.Path = replace(actual.Path)
	actual.Query = append([][2]string{}, actual.Query...)
	for i, p := range actual.Query {
		actual.Query[i] = [2]string{replace(p[0]), replace(p[1])}
	}
	actual.RequestBody = prepare(actual.RequestBody)
	r := plan.Object{}
	for k, v := range expected {
		r[k] = v
	}
	r["path"] = replace(stringValue(r["path"]))
	query := plan.Array{}
	for _, v := range array(r["query"]) {
		p := array(v)
		query = append(query, plan.Array{replace(stringValue(p[0])), replace(stringValue(p[1]))})
	}
	r["query"] = query
	body, ok := strictjson.Read(prepare(strictjson.Write(r["body"])), syncJSONBounds(), nil)
	if !ok {
		panic("prepared assertion body is not JSON")
	}
	r["body"] = body
	// Bodies have already had volatile parts removed exactly once. Removing
	// an indexed array part twice would erase a different second element.
	ch = assertionCheck(ch)
	kept := plan.Array{}
	for _, v := range assertionParts(ch) {
		if _, body := object(v)["body"]; !body {
			kept = append(kept, v)
		}
	}
	object(array(ch.Preimage["volatile"])[0])["request"] = kept
	return syncRequestMatches(ch, actual, r)
}

func unasserted4xx(ch plan.Check, e Evidence) bool {
	if ch.Preimage["family"] == "sync" && object(object(ch.Preimage["parameters"])["requests"]) != nil {
		return false
	}
	if !expectsSuccessfulStep(ch, e) {
		return false
	}
	for _, inv := range e.Invocations {
		if inv.Key["computation"] != nil || inv.Key["kind"] == "server_start" || inv.Run.Live == nil {
			continue
		}
		for _, chain := range requestChains(inv.Run.Live.Exchanges) {
			x := chain[len(chain)-1]
			if x.Class != "answered" || x.Status < 400 || x.Status >= 500 || x.Status == 401 || x.Status == 403 {
				continue
			}
			compares := false
			for _, pin := range stepRequestAssertions(ch) {
				if pin.Preimage["predicate"] == "request_sequence" {
					compares = true
					continue
				}
				n, err := strconv.Atoi(stringNumber(object(object(pin.Preimage["expected"])["literal"])["position"]))
				compares = compares || err == nil && n <= x.Position
			}
			if !compares {
				return true
			}
		}
	}
	return false
}

<<<<<<< HEAD
// Terms: only the last exchange of a position under a paged assertion is
// covered by an off-origin redirect. This also applies to sibling checks.
func pagedRedirectCovered(ch plan.Check, run observe.Run, e Evidence, x observe.Exchange) bool {
=======
func offOriginRedirect(ch plan.Check, x observe.Exchange) bool {
	if x.Class != "answered" || x.Status < 300 || x.Status >= 400 || x.OriginalLocation == "" {
		return false
	}
	location := syncLinkTarget(ch, x, x.OriginalLocation)
	return location != nil && location.Scheme+"://"+location.Host != object(ch.Subject["live"])["origin"]
}

func assertedRedirect(ch plan.Check, x observe.Exchange) bool {
>>>>>>> wip/u16afix
	if !offOriginRedirect(ch, x) {
		return false
	}
	for _, pin := range stepRequestAssertions(ch) {
<<<<<<< HEAD
		if pin.Preimage["predicate"] == "request_sequence" && object(object(pin.Preimage["expected"])["literal"])["paging"] != nil {
			// The assertion reads only through this position, including its
			// request match and any earlier sequence end.
			r := requestAssertion(pin, run, e, x.Position)
			if r.Cause == "bypass" && r.CauseExchange == syncCovered(pin, e, x, "bypass").CauseExchange {
				return true
			}
=======
		if pin.Preimage["predicate"] == "request_sequence" && object(object(object(pin.Preimage["expected"])["literal"])["paging"]) != nil {
			return true
>>>>>>> wip/u16afix
		}
	}
	return false
}
