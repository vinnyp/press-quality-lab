package decide

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func mcpResult(ch plan.Check, e Evidence) Result {
	r := Result{Outcome: "held", Level: 8}
	red := func(kind string) Result { return Result{Outcome: "not_held", FailureKind: kind, Level: 8} }
	if len(e.Invocations) == 0 {
		return comparisonFault("mcp_server_ended")
	}
	probe := ch.Preimage["probe"]
	if probe == "start" {
		for i := range e.Invocations {
			inv := e.Invocations[i]
			if inv.Run.Live != nil && inv.Run.Live.MCP != nil && inv.Run.Live.MCP.Start != nil {
				f := *inv.Run.Live
				f.MCP = f.MCP.Start
				inv.Run.Live = &f
				e.Invocations[i] = inv
			}
		}
	}
	for _, inv := range e.Invocations {
		if inv.Run.Live == nil || inv.Run.Live.MCP == nil {
			panic(&plan.Fault{Rule: "QL8", Cause: "MCP invocation lacks wire facts"})
		}
	}
	for _, inv := range e.Invocations {
		if inv.Run.Live.MCP.InputRequired {
			return comparisonFault("mcp_input_required")
		}
	}
	for _, inv := range e.Invocations {
		if inv.Run.Live.MCP.Cut {
			return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "result_cut", Level: 8}
		}
	}
	if ch.Preimage["probe"] != "forced_budget" {
		for _, inv := range e.Invocations {
			m := inv.Run.Live.MCP
			if m.Kind != "result" {
				continue
			}
			var calls strictjson.Object
			if inv.Key["kind"] == "server_start" {
				calls = object(object(object(ch.Subject["live"])["mcp"])["calls_per_start"])
			} else {
				tool := plan.MCPTool(ch.Subject, inv.Key["tool"])
				if tool["invalid_arguments"] != nil && strictjson.EqualJSON(tool["invalid_arguments"], inv.Key["arguments"]) {
					continue
				}
				calls = object(tool["calls"])
			}
			minimum, err := strconv.Atoi(fmt.Sprint(calls["min"]))
			if err != nil || minimum == 0 {
				continue
			}
			answered := true
			for _, x := range inv.Run.Live.Exchanges {
				answered = answered && x.Class == "answered"
			}
			if answered && len(inv.Run.Live.Exchanges) < minimum {
				return Result{Outcome: NotObserved, Reason: "network_unverifiable", Cause: "bypass", Level: 8}
			}
		}
	}

	for _, inv := range e.Invocations {
		if inv.Run.Live.MCP.Faulted {
			return red("predicate")
		}
	}
	last := e.Invocations[len(e.Invocations)-1].Run.Live.MCP
	success := last.Kind == "result"
	switch probe {
	case "start":
		if !success {
			return red("predicate")
		}
	case "listing":
		want := []string{}
		for _, v := range array(object(ch.Preimage["parameters"])["tools"]) {
			want = append(want, fmt.Sprint(v))
		}
		got := append([]string{}, last.Names...)
		sort.Strings(got)
		sort.Strings(want)
		if !success || !sameStrings(slices.Compact(got), slices.Compact(want)) {
			return red("predicate")
		}
	case "call", "recovers":
		if !success {
			return red("predicate")
		}
	case "invalid":
		if last.Kind != "error_result" && last.Kind != "rpc_error" {
			return red("predicate")
		}
	case "bounding":
		n := int64(len(last.Content))
		r.TargetSize = &n
		bound, err := strconv.ParseInt(fmt.Sprint(object(ch.Preimage["parameters"])["bound"]), 10, 64)
		if err != nil {
			panic(&plan.Fault{Rule: "QL8", Cause: "invalid planned MCP result bound"})
		}
		if n > bound {
			return red("predicate")
		}
	case "forced_budget":
		return mcpForcedBudget(ch, e)
	}
	return r
}
func sameStrings(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func mcpForcedBudget(ch plan.Check, e Evidence) Result {
	red := func() Result { return Result{Outcome: "not_held", FailureKind: "predicate", Level: 8} }
	if len(e.Invocations) != 3 {
		panic(&plan.Fault{Rule: "QL8", Cause: "forced budget needs three calls"})
	}
	a, b, c := e.Invocations[0].Run.Live.MCP, e.Invocations[1].Run.Live.MCP, e.Invocations[2].Run.Live.MCP
	output := object(object(ch.Preimage["parameters"])["output_budget"])
	for _, m := range []*observe.MCPFacts{a, c} {
		if m.Kind != "result" {
			return comparisonFault("unbudgeted_error")
		}
	}
	for _, m := range []*observe.MCPFacts{a, c} {
		if mcpSignal(m, object(output["signal"])) {
			return comparisonFault("unbudgeted_truncated")
		}
	}
	size := func(m *observe.MCPFacts) int64 {
		if output["unit"] == "items" {
			v, ok := strictjson.Read(m.Content, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
			if !ok {
				return 0
			}
			value, ok := jsonPointer(v, fmt.Sprint(output["items"]))
			if !ok {
				return 0
			}
			return int64(len(array(value)))
		}
		return int64(len(m.Content))
	}
	budget, err := strconv.ParseInt(fmt.Sprint(object(ch.Preimage["parameters"])["budget"]), 10, 64)
	if err != nil {
		panic(&plan.Fault{Rule: "QL8", Cause: "invalid forced budget"})
	}
	if size(a) <= budget || size(c) <= budget {
		return comparisonFault("budget_fits")
	}
	chains := func(inv observe.Invocation) []observe.Exchange {
		var out []observe.Exchange
		for _, x := range inv.Run.Live.Exchanges {
			if len(out) == 0 || out[len(out)-1].Position != x.Position {
				out = append(out, x)
			}
		}
		return out
	}
	first, small, last := chains(e.Invocations[0]), chains(e.Invocations[1]), chains(e.Invocations[2])
	parts := append(strictjson.Array{}, array(liveVolatile(ch)["request"])...)
	if part := output["budget_part"]; part != nil {
		parts = append(parts, part)
	}
	diverged := func(x observe.Exchange) Result {
		r := comparisonFault("budget_diverged")
		r.CauseExchange = exchangeName(e.Invocations[1].Key, x)
		return r
	}
	if len(small) > len(first) {
		return diverged(small[len(first)])
	}
	for i, x := range small {
		if !equalRequests(x, first[i], parts) {
			return diverged(x)
		}
	}
	if len(first) != len(last) {
		return comparisonFault("runs_not_comparable")
	}
	for i, x := range first {
		if !equalRequests(x, last[i], array(liveVolatile(ch)["request"])) {
			return comparisonFault("runs_not_comparable")
		}
	}
	// Compare each chain's last answered response, after pairing first requests.
	responses := func(inv observe.Invocation) []observe.Exchange {
		var out []observe.Exchange
		for _, x := range inv.Run.Live.Exchanges {
			if x.Class != "answered" {
				continue
			}
			if len(out) > 0 && out[len(out)-1].Position == x.Position {
				out[len(out)-1] = x
			} else {
				out = append(out, x)
			}
		}
		return out
	}
	x, y := responses(e.Invocations[0]), responses(e.Invocations[2])
	if len(x) != len(first) || len(y) != len(last) {
		return comparisonFault("runs_not_comparable")
	}
	for i := range x {
		a, _ := comparisonBody(x[i].ResponseBody, array(liveVolatile(ch)["response"]), false)
		b, _ := comparisonBody(y[i].ResponseBody, array(liveVolatile(ch)["response"]), false)
		if x[i].Status != y[i].Status || !bytes.Equal(a, b) {
			return comparisonFault("remote_data_changed")
		}
	}
	if b.Kind != "result" || !mcpSignal(b, object(output["signal"])) || size(b) >= size(a) {
		return red()
	}
	return Result{Outcome: "held", Level: 8}
}

func mcpSignal(m *observe.MCPFacts, signal strictjson.Object) bool {
	if text, ok := signal["contains"].(string); ok {
		if signal["stream"] == "stderr" {
			return strings.Contains(m.ErrorMessage, text)
		}
		return bytes.Contains(m.Content, []byte(text))
	}
	if pointer, ok := signal["pointer"].(string); ok {
		v, valid := strictjson.Read(m.Content, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
		if !valid {
			return false
		}
		value, found := jsonPointer(v, pointer)
		return found && strictjson.EqualJSON(value, signal["value"])
	}
	return false
}

// exchangeName follows QL40's canonical name, including its long-key form.
func exchangeName(key observe.Key, x observe.Exchange) string {
	obj := strictjson.Object{"key": strictjson.Object(key), "method": x.Method, "position": strictjson.Number(strconv.Itoa(x.Position)), "ordinal": strictjson.Number(strconv.Itoa(x.Ordinal))}
	canonical := func(v any) []byte {
		b, err := jcs.Canonical(v)
		if err != nil {
			panic(&plan.Fault{Rule: "QL40", Cause: "exchange name canonicalization"})
		}
		return b
	}
	b := canonical(obj)
	if utf8.RuneCount(b) > 4096 || key["family"] == "sync" && key["probe"] == "search" {
		sum := sha256.Sum256(canonical(strictjson.Object(key)))
		obj["key"] = fmt.Sprintf("sha256:%x", sum)
		b = canonical(obj)
	}
	return string(b)
}
