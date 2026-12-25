package decide

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/url"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// LiveScaffoldFault reports an unknown live family as an engine fault.
// Completed checks remain available in the fault report.
type LiveScaffoldFault struct{ *plan.Fault }

func (e *LiveScaffoldFault) Unwrap() error { return e.Fault }

// LiveDecisionFault prevents unfinished families from entering offline predicates.
func LiveDecisionFault(ch plan.Check) *LiveScaffoldFault {
	if ch.Preimage["family"] == "sync" {
		return nil
	}
	switch ch.Preimage["family"] {
	case nil:
		return nil
	case "discovery", "bare", "byte_bound", "exit_codes", "store_unchanged", "determinism", "error_path", "key_leak", "mcp", "source_label", "exclusion":
		return nil
	}
	return &LiveScaffoldFault{&plan.Fault{Rule: "QE16", Cause: fmt.Sprintf("decision unavailable: unknown live family %v", ch.Preimage["family"])}}
}

func liveLevel8(ch plan.Check, c observe.Controls, e Evidence) Result {
	if ch.Preimage["family"] == "key_leak" {
		return keyLeakResult(e.KeyLeak, 8)
	}
	if fault := LiveDecisionFault(ch); fault != nil {
		return Result{Fault: fault, Level: 8}
	}
	if ch.Preimage["family"] == "mcp" {
		return mcpResult(ch, e)
	}
	if ch.Preimage["family"] == "determinism" {
		return liveDeterminism(ch, e)
	}
	if ch.Preimage["family"] == "source_label" {
		return liveSourceLabel(ch, e)
	}
	if ch.Preimage["family"] == "error_path" {
		return liveErrorPath(ch, e)
	}
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" {
		return syncRunResult(ch, e)
	}
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "enumeration" {
		return syncEnumerationResult(ch, e)
	}
	if ch.Preimage["family"] == "sync" {
		return syncStoreResult(ch, e)
	}
	if requestPredicate(ch) {
		return Result{Outcome: "held", Level: 8}
	}
	if ch.Preimage["family"] == nil {
		return liveAuthoredPredicate(ch, c, e)
	}
	return level8(ch, c, e)
}

func comparisonFault(cause string) Result {
	return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: cause, Level: 8}
}

func incomparable(detail string) Result {
	r := comparisonFault("runs_not_comparable")
	r.ComparisonDetail = detail
	return r
}

func liveDeterminism(ch plan.Check, e Evidence) Result {
	if len(e.Invocations) != 2 {
		return incomparable("two runs were not available")
	}
	var outputs [2][]byte
	var sizes [2]int64
	var chains [2][][]observe.Exchange
	volatile := liveVolatile(ch)
	emptyRows := emptyRowsComparison(ch, e)
	for i, inv := range e.Invocations {
		r := inv.Run
		if r.Live == nil || !AcceptedInvocationCode(ch, inv.Key, r.End.Code) || r.End.Signal != 0 || r.End.SignalName != "" || r.End.EngineKilled || r.Live.CouldNotStart {
			return incomparable("a run failed")
		}
		nonempty := false
		for _, x := range r.Live.Exchanges {
			if x.Refusal != "" {
				continue
			}
			if len(chains[i]) == 0 || chains[i][len(chains[i])-1][0].Position != x.Position {
				chains[i] = append(chains[i], nil)
			}
			chains[i][len(chains[i])-1] = append(chains[i][len(chains[i])-1], x)
			_, size := comparisonBody(x.ResponseBody, array(volatile["response"]), false)
			nonempty = nonempty || x.Class == "answered" && (size > 0 || emptyRows)
		}
		if !nonempty {
			return incomparable("a run had no answered exchange with a non-empty body outside volatile response parts")
		}
		raw := r.Stdout
		if r.Live.BaseURL != "" {
			raw = bytes.ReplaceAll(raw, []byte(r.Live.BaseURL), []byte("{BASE_URL}"))
			encoded, err := json.Marshal(r.Live.BaseURL)
			if err != nil {
				panic(err)
			}
			raw = bytes.ReplaceAll(raw, encoded[1:len(encoded)-1], []byte("{BASE_URL}"))
			escaped := strings.ReplaceAll(string(encoded[1:len(encoded)-1]), "/", `\/`)
			raw = bytes.ReplaceAll(raw, []byte(escaped), []byte("{BASE_URL}"))
		}
		outputs[i], sizes[i] = comparisonBody(raw, array(volatile["output"]), true)
	}
	if len(chains[0]) != len(chains[1]) {
		return incomparable("requests differed: different numbers of request chains")
	}
	changed := false
	for i, a := range chains[0] {
		b := chains[1][i]
		if !equalRequests(a[0], b[0], array(volatile["request"])) {
			return incomparable("requests differed: paired first requests did not match")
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
			return incomparable("a request chain has no answered exchange")
		}
		xb, _ := comparisonBody(x.ResponseBody, array(volatile["response"]), false)
		yb, _ := comparisonBody(y.ResponseBody, array(volatile["response"]), false)
		changed = changed || x.Status != y.Status || !bytes.Equal(xb, yb)
	}
	if changed {
		return comparisonFault("remote_data_changed")
	}
	for _, inv := range e.Invocations {
		if inv.Run.StdoutCut {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
		}
	}
	n := min(sizes[0], sizes[1])
	r := Result{Outcome: "held", Level: 8, TargetSize: &n, Expected: string(outputs[0])}
	if !bytes.Equal(outputs[0], outputs[1]) {
		r.Outcome = "not_held"
		r.FailureKind = "predicate"
	} else if n == 0 && !emptyRows {
		r.Outcome = NotObserved
		r.Reason = "empty_target"
		r.Cause = "empty_comparison"
	}
	return r
}

func equalRequests(a, b observe.Exchange, parts strictjson.Array) bool {
	return equalRequestParts(a, b, parts, parts)
}

func equalRequestParts(a, b observe.Exchange, left, right strictjson.Array) bool {
	normalize := func(x observe.Exchange, parts strictjson.Array) any {
		path := strings.Split(strings.TrimPrefix(x.Path, "/"), "/")
		query := append([][2]string{}, x.Query...)
		bodyParts := strictjson.Array{}
		for _, v := range parts {
			p := object(v)
			if n, ok := p["path"]; ok {
				i, err := strconv.Atoi(fmt.Sprint(n))
				if err == nil && i >= 0 && i < len(path) {
					path[i] = "{VOLATILE}"
				}
			}
			if name, ok := p["query"].(string); ok {
				kept := query[:0]
				for _, q := range query {
					if q[0] != name {
						kept = append(kept, q)
					}
				}
				query = kept
			}
			if pointer, ok := p["body"]; ok {
				bodyParts = append(bodyParts, pointer)
			}
		}
		sort.Slice(query, func(i, j int) bool {
			return query[i][0] < query[j][0] || query[i][0] == query[j][0] && query[i][1] < query[j][1]
		})
		body, _ := comparisonBody(x.RequestBody, bodyParts, false)
		return []any{x.Method, path, query, string(body), string(x.Credentials)}
	}
	return reflect.DeepEqual(normalize(a, left), normalize(b, right))
}

// comparisonBody applies patterns before parsing, then removes pointer values.
// A non-JSON body compares literally; JSON numbers retain exact decimal values.
func comparisonBody(raw []byte, parts strictjson.Array, output bool) ([]byte, int64) {
	generated := make([]bool, len(raw))
	if output {
		for _, v := range parts {
			if pattern, ok := object(v)["pattern"].(string); ok {
				matches := regexp.MustCompile(pattern).FindAllIndex(raw, -1)
				var next []byte
				var flags []bool
				last := 0
				for _, match := range matches {
					next = append(next, raw[last:match[0]]...)
					flags = append(flags, generated[last:match[0]]...)
					next = append(next, []byte("{VOLATILE}")...)
					for range len("{VOLATILE}") {
						flags = append(flags, true)
					}
					last = match[1]
				}
				next = append(next, raw[last:]...)
				flags = append(flags, generated[last:]...)
				raw, generated = next, flags
			}
		}
	}
	roots := syncReadParts(raw, "", output)
	if len(roots) == 1 {
		for _, p := range parts {
			pointer, valid := p.(string)
			if output {
				pointer, valid = object(p)["pointer"].(string)
			}
			if valid {
				raw = removeComparisonJSON(raw, pointer)
			}
		}
		roots = syncReadParts(raw, "", output)
		if len(roots) != 1 {
			panic("comparison removal produced invalid JSON")
		}
		value := comparisonValue(roots[0])
		encoded, err := jcs.Canonical(value)
		if err != nil {
			encoded = raw
		}
		if !comparisonLeaf(value) {
			return encoded, 0
		}
		return encoded, int64(len(encoded))
	}
	var size int64
	for i, b := range raw {
		if !generated[i] && !strings.ContainsRune(" \t\n\r\f\v", rune(b)) {
			size++
		}
	}
	return raw, size
}
func comparisonLeaf(v any) bool {
	switch x := v.(type) {
	case syncRawString:
		return true
	case syncObject:
		for _, m := range x {
			if comparisonLeaf(m.value) {
				return true
			}
		}
	case strictjson.Object:
		for _, w := range x {
			if comparisonLeaf(w) {
				return true
			}
		}
	case strictjson.Array:
		for _, w := range x {
			if comparisonLeaf(w) {
				return true
			}
		}
	case string:
		return strings.ReplaceAll(x, "{VOLATILE}", "") != ""
	case bool, strictjson.Number:
		return true
	}
	return false
}

// PositionLiveExchanges applies the request-chain definition after all requests
// have ended. Wire positions are arrival ordinals, not request-chain positions.
func PositionLiveExchanges(ch plan.Check, xs []observe.Exchange) {
	sort.SliceStable(xs, func(i, j int) bool { return xs[i].Position < xs[j].Position })
	parts := array(liveVolatile(ch)["request"])
	position, ordinal := 0, 0
	for i := range xs {
		joined := false
		if i > 0 {
			prev, current := xs[i-1], xs[i]
			if prev.EndKnown && current.Started.Milliseconds() >= prev.Ended.Milliseconds() {
				if prev.Class != "answered" {
					joined = equalRequests(prev, current, parts)
				}
				if prev.Class == "answered" && prev.Status >= 300 && prev.Status < 400 && prev.Location != "" {
					u, err := url.Parse(prev.Location)
					if err == nil {
						query := [][2]string{}
						for n, vs := range u.Query() {
							for _, v := range vs {
								query = append(query, [2]string{n, v})
							}
						}
						redirected := current
						redirected.Path = u.EscapedPath()
						redirected.Query = query
						joined = equalRequests(redirected, current, nil)
					}
				}
			}
		}
		if joined {
			ordinal++
		} else {
			position++
			ordinal = 1
		}
		xs[i].Position, xs[i].Ordinal = position, ordinal
	}
}

// liveVolatile selects the declaration for this invocation, not its position in
// the check's list (authored checks may include several invocation selectors).
func liveVolatile(ch plan.Check) strictjson.Object {
	inv := object(ch.Preimage["invocation"])
	if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" {
		inv = plan.Object{"words": object(ch.Preimage["parameters"])["command"]}
	}
	var selected strictjson.Object
	longest := -1
	for _, v := range array(ch.Preimage["volatile"]) {
		entry := object(v)
		selector := object(entry["invocation"])
		if selector["tool"] != nil || inv["tool"] != nil {
			if selector["tool"] == inv["tool"] {
				return entry
			}
			continue
		}
		words, actual := array(selector["words"]), array(inv["words"])
		if len(words) > longest && len(words) <= len(actual) && reflect.DeepEqual(words, actual[:len(words)]) {
			selected = entry
			longest = len(words)
		}
	}
	return selected
}

func liveSourceLabel(ch plan.Check, e Evidence) Result {
	if len(e.Invocations) != 1 {
		return comparisonFault("fallback_not_taken")
	}
	run := e.Invocations[0].Run
	if run.StdoutCut {
		return Result{Outcome: NotObserved, Reason: "harness_fault", Level: 8}
	}
	field := object(ch.Preimage["parameters"])
	values := syncOutputParts(run.Stdout, syncString(field["pointer"]))
	held := len(values) > 0
	for _, v := range values {
		held = held && bytes.Equal(syncCanonical(v), syncCanonical(field[syncString(ch.Preimage["probe"])]))
	}
	r := Result{Outcome: "held", Level: 8}
	if !held {
		r.Outcome = "not_held"
		r.FailureKind = "predicate"
	}
	return r
}

func sourceLabelSyncCondition(ch plan.Check, e Evidence) Result {
	sync := object(object(ch.Subject["live"])["sync"])
	own := ch
	own.Preimage = plan.Object{"family": "sync", "probe": "run", "parameters": sync, "words": sync["command"]}
	for _, inv := range e.Captures {
		if inv.Key["family"] != "sync" || inv.Key["probe"] != "run" {
			continue
		}
		run := inv.Run
		if run.Live == nil || run.CopyChanged || run.End.EngineKilled || run.End.Signal != 0 || run.End.SignalName != "" || run.Live.CouldNotStart || !acceptedCode(own, run.End.Code) || run.Live.Timing.OverBudget || run.Live.Timing.AtCeiling {
			return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "sync_ended", Level: 7}
		}
		return Result{}
	}
	return Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "sync_ended", Level: 7}
}
