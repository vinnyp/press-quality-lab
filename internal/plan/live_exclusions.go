package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"sort"
)

// Exclusion records the declaration and the checks removed by QL67.
// Removed checks retain declaration evidence only; none is scheduled.
type Exclusion struct {
	Entry    Object
	Reason   string
	Checks   []Check
	Runbooks Array
}

func excluded(c Object) bool { _, present := c["must_not_run"]; return present }

// exclusionInput supplies QL12's API-reaching interpretation only for placement.
// Checks keep the original subject so placeholders retain their usual effects.
func exclusionInput(in Input) Input {
	s := copyObject(in.Subject)
	l := copyObject(obj(s["live"]))
	s["live"] = l
	normalize := func(entries Array) Array {
		out := Array{}
		for _, v := range entries {
			c := copyObject(obj(v))
			if excluded(c) {
				if _, present := c["calls"]; !present {
					c["calls"] = Object{"min": number(1), "max": number(1)}
				}
			}
			out = append(out, c)
		}
		return out
	}
	l["commands"] = normalize(arr(l["commands"]))
	if m := obj(l["mcp"]); m != nil && !placeholder(l["mcp"]) {
		m = copyObject(m)
		m["tools"] = normalize(arr(m["tools"]))
		l["mcp"] = m
	}
	in.Subject = s
	return in
}

func (b *liveBuilder) toolBlocked(c Object) bool {
	return writerBlocked(c) || c["destructive"] == true && !b.in.includes("destructive-guard")
}

func (b *liveBuilder) applyExclusions(original Input) {
	for _, v := range arr(obj(original.Subject["live"])["commands"]) {
		c := obj(v)
		if excluded(c) {
			b.p.Exclusions = append(b.p.Exclusions, Exclusion{Entry: Object{"words": c["words"]}, Reason: text(c["must_not_run"]), Runbooks: Array{}})
		}
	}
	for _, v := range arr(obj(obj(original.Subject["live"])["mcp"])["tools"]) {
		c := obj(v)
		if excluded(c) {
			b.p.Exclusions = append(b.p.Exclusions, Exclusion{Entry: Object{"tool": c["name"]}, Reason: text(c["must_not_run"]), Runbooks: Array{}})
		}
	}
	books := append(append(Array{}, arr(original.Subject["runbooks"])...), arr(obj(original.Subject["live"])["runbooks"])...)
	uses := func(ch Check, entry Object) bool {
		if ch.Preimage["family"] == "discovery" {
			return false
		}
		if name := ch.Preimage["runbook"]; name != nil {
			for _, v := range books {
				book := obj(v)
				if book["name"] != name {
					continue
				}
				for _, sv := range arr(book["steps"]) {
					st := obj(sv)
					call := obj(st["call"])
					if entry["tool"] != nil {
						if call["tool"] == entry["tool"] {
							return true
						}
					} else {
						w := st["words"]
						if call != nil {
							w = call["words"]
						}
						if same(DeclaredCommand(original.Subject, arr(w))["words"], entry["words"]) {
							return true
						}
					}
				}
			}
			return false
		}
		for _, key := range ch.Keys {
			if entry["tool"] != nil {
				if key["kind"] == "tool_call" && key["tool"] == entry["tool"] {
					return true
				}
			} else if key["words"] != nil && same(DeclaredCommand(original.Subject, arr(key["words"]))["words"], entry["words"]) {
				return true
			}
		}
		inv := obj(ch.Preimage["invocation"])
		if entry["tool"] != nil {
			return inv["tool"] == entry["tool"]
		}
		if inv["words"] != nil && same(DeclaredCommand(original.Subject, append(append(Array{}, arr(inv["words"])...), arr(inv["args"])...))["words"], entry["words"]) {
			return true
		}
		sync := obj(b.live["sync"])
		if ch.Preimage["family"] == "sync" || ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" {
			if same(DeclaredCommand(original.Subject, append(append(Array{}, arr(sync["command"])...), arr(liveCommand(original.Subject, arr(sync["command"]))["live_args"])...))["words"], entry["words"]) {
				return true
			}
			if ch.Preimage["family"] == "sync" {
				name := text(ch.Preimage["probe"])
				switch name {
				case "completeness", "enumeration":
					name = "list"
				case "nonsense":
					name = "search"
				}
				declaration := obj(sync[name])
				return same(DeclaredCommand(original.Subject, append(append(Array{}, arr(declaration["words"])...), arr(declaration["store_only_args"])...))["words"], entry["words"])
			}
		}
		return false
	}
	lost := map[string]map[int]bool{}
	indices := map[int]int{}
	kept := []Check{}
	for i, ch := range b.p.Checks {
		removed := false
		for j := range b.p.Exclusions {
			ex := &b.p.Exclusions[j]
			if !uses(ch, ex.Entry) {
				continue
			}
			removed = true
			if name := ch.Preimage["runbook"]; name != nil {
				if !containsName(ex.Runbooks, name) {
					ex.Runbooks = append(ex.Runbooks, name)
				}
			} else {
				ex.Checks = append(ex.Checks, ch)
			}
			if ch.Required["crediting"] == true {
				dim := text(ch.Preimage["dimension"])
				if lost[dim] == nil {
					lost[dim] = map[int]bool{}
				}
				lost[dim][j] = true
			}
		}
		if !removed {
			ch.Subject = original.Subject
			indices[i] = len(kept)
			kept = append(kept, ch)
		}
	}
	// QE25 orders the listed removals independently of the execution schedule.
	for i := range b.p.Exclusions {
		sort.SliceStable(b.p.Exclusions[i].Checks, func(a, c int) bool {
			return exclusionCheckOrder(b.p.Exclusions[i].Checks[a]) < exclusionCheckOrder(b.p.Exclusions[i].Checks[c])
		})
	}
	b.p.Checks = kept
	keptBooks := []Runbook{}
	for _, book := range b.p.Runbooks {
		keep := false
		for si := range book.Steps {
			st := &book.Steps[si]
			next := []int{}
			for _, i := range st.Required {
				if n, ok := indices[i]; ok {
					next = append(next, n)
					keep = true
				}
			}
			st.Required = next
		}
		if keep {
			keptBooks = append(keptBooks, book)
		}
	}
	b.p.Runbooks = keptBooks
	if len(b.p.Exclusions) > 0 {
		b.compactToolPositions()
	}
	for _, dim := range []string{"availability", "execution", "graceful-failure", "robustness", "response-correctness", "determinism", "provenance-honesty", "completeness-signaling", "output-conformance", "flag-conformance", "bounding", "discoverability", "error-message-quality", "token-economy", "side-effect-integrity", "idempotency", "destructive-guard", "pii-secret-hygiene"} {
		if len(lost[dim]) == 0 {
			continue
		}
		remaining := false
		for _, ch := range kept {
			if ch.Preimage["dimension"] == dim && ch.Required["crediting"] == true && !emptyGeneratedTarget(ch) {
				remaining = true
			}
		}
		if remaining {
			continue
		}
		entries := Array{}
		for i, ex := range b.p.Exclusions {
			if lost[dim][i] {
				entries = append(entries, ex.Entry)
			}
		}
		b.add("exclusion", "gap", dim, nil, nil, Object{"excluded": entries}, true, false, nil)
	}
	for i := range b.p.Checks {
		b.p.Checks[i].Subject = original.Subject
	}
}

func emptyGeneratedTarget(ch Check) bool {
	f := ch.Preimage["family"]
	return (f == "byte_bound" || f == "exit_codes" || f == "store_unchanged") && ch.Preimage["invocation"] == nil
}

// compactToolPositions numbers the calls that remain in each start, including
// authored setup steps with no in-scope check of their own.
func (b *liveBuilder) compactToolPositions() {
	positions := map[string]map[int]int{}
	startName := func(key Object) string { return string(strictjson.Write(key["start"])) }
	visit := func(key Object) {
		if key["kind"] != "tool_call" {
			return
		}
		start := startName(key)
		if positions[start] == nil {
			positions[start] = map[int]int{}
		}
		positions[start][intValue(key["position"])] = 0
	}
	for _, ch := range b.p.Checks {
		for _, key := range ch.Keys {
			visit(key)
		}
	}
	for _, book := range b.p.Runbooks {
		for _, step := range book.Steps {
			visit(step.Key)
		}
	}
	for _, mapping := range positions {
		ordered := make([]int, 0, len(mapping))
		for old := range mapping {
			ordered = append(ordered, old)
		}
		sort.Ints(ordered)
		for i, old := range ordered {
			mapping[old] = i + 1
		}
	}
	rewrite := func(key Object) Object {
		if key["kind"] != "tool_call" {
			return key
		}
		key = copyObject(key)
		key["position"] = number(positions[startName(key)][intValue(key["position"])])
		return key
	}
	for i := range b.p.Checks {
		for j, key := range b.p.Checks[i].Keys {
			b.p.Checks[i].Keys[j] = rewrite(key)
		}
	}
	for i := range b.p.Runbooks {
		for j, step := range b.p.Runbooks[i].Steps {
			b.p.Runbooks[i].Steps[j].Key = rewrite(step.Key)
		}
	}
}

var exclusionCheckRows = []struct {
	family string
	probes []string
}{
	{"discovery", []string{""}}, {"bare", []string{""}},
	{"byte_bound", []string{""}}, {"exit_codes", []string{""}},
	{"store_unchanged", []string{""}}, {"determinism", []string{""}},
	{"source_label", []string{"remote", "store"}},
	{"error_path", []string{"key_unset", "canary_bad_key", "injected_429", "injected_5xx", "closed_port"}},
	{"mcp", []string{"start", "listing", "hints", "call", "invalid", "recovers", "bounding", "forced_budget"}},
	{"sync", []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"}},
	{"key_leak", []string{""}}, {"exclusion", []string{"gap"}},
}

func exclusionCheckOrder(ch Check) int {
	family, probe := text(ch.Preimage["family"]), text(ch.Preimage["probe"])

	rank := 0
	for _, row := range exclusionCheckRows {
		for _, name := range row.probes {
			if family == row.family && probe == name {
				return rank
			}
			rank++
		}
	}
	return rank
}
