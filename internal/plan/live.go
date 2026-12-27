package plan

import (
	"fmt"
	"math/big"
	"sort"
	"strconv"
	"unicode/utf8"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// Omission is declaration evidence for a check or runbook outside the mode.
// It carries no outcome; reporting and judging belong to later stages.
type Omission struct {
	Family, Probe, Runbook, Cause string
	Target                        Object
}

func number(n int) any { return strictjson.Number(strconv.Itoa(n)) }

func copyObject(o Object) Object {
	n := Object{}
	for k, v := range o {
		n[k] = v
	}
	return n
}
func liveCommand(s Object, words Array) Object {
	c := DeclaredCommand(s, words)
	if c == nil {
		return nil
	}
	for _, v := range arr(obj(s["live"])["commands"]) {
		if same(obj(v)["words"], c["words"]) {
			return obj(v)
		}
	}
	return nil
}
func liveTool(s Object, name any) Object {
	for _, v := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
		if obj(v)["name"] == name {
			return obj(v)
		}
	}
	return nil
}
func writerBlocked(c Object) bool { return c["remote_effect"] == "writes" && c["remote_safe"] == false }
func once(c Object) bool          { return c["remote_effect"] == "writes" && c["remote_safe"] == "once" }
func liveRunnable(c Object) bool {
	if c == nil || writerBlocked(c) {
		return false
	}
	for _, v := range c {
		if placeholder(v) {
			return false
		}
	}
	return true
}
func commandInvocation(c Object, words Array) Object {
	a := append(Array{}, arr(c["live_args"])...)
	if f := obj(c["per_grade_arg"])["flag"]; f != nil {
		a = append(a, text(f)+"={PER_GRADE}")
	}
	return Object{"words": words, "args": a}
}
func toolArguments(c Object, v any) any {
	if f := obj(c["per_grade_arg"])["argument"]; f != nil {
		o := copyObject(obj(v))
		o[text(f)] = "{PER_GRADE}"
		return o
	}
	return v
}

// ProbeKey is QL56's generated CLI key. The caller supplies the invocation's
// occurrence, including any live arguments in words.
func ProbeKey(family string, probe any, words Array, occurrence int) Object {
	return Object{"kind": "probe", "family": family, "probe": probe, "words": words, "occurrence": number(occurrence)}
}

// MCPBudgetedStartOccurrence identifies the forced-budget arm between its
// unbudgeted before and after starts.
const MCPBudgetedStartOccurrence = 3

// ServerStartKey identifies a server's owner, separately from its tool calls.
func ServerStartKey(runbook, family any, occurrence int) Object {
	return Object{"kind": "server_start", "runbook": runbook, "family": family, "occurrence": number(occurrence)}
}

// ToolCallKey fixes canonical argument values independently of check identities.
func ToolCallKey(start Object, name, arguments any, position int) Object {
	return Object{"kind": "tool_call", "start": start, "tool": name, "arguments": arguments, "position": number(position)}
}

// EnumerationKey names one page of an engine enumeration.
func EnumerationKey(when string, page int) Object {
	return Object{"kind": "enumeration", "when": when, "page": number(page)}
}

// LiveStepKey identifies an authored CLI step, with sorted declared env names.
func LiveStepKey(s Object, runbook, step any, position int, words Array) Object {
	names := Array{}
	for n := range obj(obj(s["live"])["env"]) {
		names = append(names, n)
	}
	sort.Slice(names, func(i, j int) bool { return text(names[i]) < text(names[j]) })
	return Object{"kind": "step", "runbook": runbook, "step": step, "position": number(position), "words": words, "env": names}
}

// liveBuilder keeps declaration decisions in one path for ids and scheduling.
type liveBuilder struct {
	in         Input
	p          Plan
	live       Object
	seed       any
	book       Array
	env        Object
	err        error
	books      Array
	onceOwners map[string]onceOwner
}

func buildLive(in Input) (Plan, error) {
	if in.Mode != LiveMode && in.Mode != ReplayMode {
		return Plan{}, &Fault{"QL1", "unknown mode"}
	}
	for _, scope := range in.Scopes {
		if scope != "conformance" && scope != "destructive" && scope != "steering" {
			return Plan{}, &Fault{"QL1", "unsupported live scope"}
		}
	}
	if in.Subject["subject_file_version"] != "1.1" && in.Subject["subject_file_version"] != "1.2" && in.Subject["subject_file_version"] != "1.3" && in.Subject["subject_file_version"] != "1.4" {
		return Plan{}, &Fault{"QL9", "live mode needs subject version 1.1, 1.2, 1.3 or 1.4"}
	}
	original := in
	in = exclusionInput(in)
	b := &liveBuilder{in: in, live: obj(in.Subject["live"]), env: Object{}, p: Plan{input: in, SubjectDirectory: in.SubjectDirectory, Scopes: append([]rulebook.Scope(nil), in.Scopes...), Checks: []Check{}}}
	if placeholder(in.Subject["seed"]) {
		b.seed = in.Subject["seed"]
	} else if in.Subject["seed"] != nil {
		b.seed, b.err = SeedDigest(in.Seed)
		if b.err != nil {
			return Plan{}, b.err
		}
	}
	b.book = append(Array{}, arr(in.Subject["bookkeeping"])...)
	sort.Slice(b.book, func(i, j int) bool { return text(b.book[i]) < text(b.book[j]) })
	for n, v := range obj(b.live["env"]) {
		b.env[n] = hash([]byte(text(v)))
	}
	b.selectBooks()
	b.reserveOnce()
	b.generated()
	b.authored()
	b.add("key_leak", nil, "pii-secret-hygiene", nil, nil, b.leakParameters(), true, false, nil)
	if b.err != nil {
		return Plan{}, b.err
	}
	b.shareOnce()
	b.prompts()
	b.applyExclusions(original)
	b.p.input = original
	if b.err != nil {
		return Plan{}, b.err
	}
	for i := range b.p.Checks {
		ch := &b.p.Checks[i]
		ex := obj(ch.Preimage["expected"])
		for _, value := range []any{obj(ex["precondition"])["computation"], ex["computation"]} {
			if comp := obj(value); comp != nil {
				ch.Keys = append(ch.Keys, Object{"computation": comp["argv"], "runbook": ch.Preimage["runbook"], "step": ch.Preimage["step"], "words": nil, "home": "scratch"})
			}
		}
	}
	return b.p, nil
}
func (b *liveBuilder) omit(f, p, cause string, target Object) {
	b.p.Omitted = append(b.p.Omitted, Omission{Family: f, Probe: p, Cause: cause, Target: target})
}
func (b *liveBuilder) selectBooks() {
	appendBook := func(r Object, modes Array) {
		included := false
		for _, m := range modes {
			if m == string(b.in.Mode) {
				included = true
			}
		}
		cause := "mode"
		if included {
			cause = ""
		}
		for _, v := range arr(r["steps"]) {
			st := obj(v)
			call := obj(st["call"])
			w := arr(st["words"])
			if call != nil {
				w = arr(call["words"])
			}
			c := liveCommand(b.in.Subject, w)
			if call["tool"] != nil {
				c = liveTool(b.in.Subject, call["tool"])
			}
			if cause == "" && (writerBlocked(c) || call["tool"] != nil && b.toolBlocked(c)) {
				cause = "remote_unsafe"
			}
			if cause == "" && call["tool"] == nil && DeclaredCommand(b.in.Subject, w)["class"] == "destructive" && !b.in.includes("destructive-guard") {
				cause = "scope"
			}
		}
		if cause != "" {
			b.p.Omitted = append(b.p.Omitted, Omission{Runbook: text(r["name"]), Cause: cause})
			return
		}
		inScope := false
		for _, sv := range arr(r["steps"]) {
			for _, cv := range arr(obj(sv)["checks"]) {
				if b.in.includes(text(obj(cv)["dimension"])) {
					inScope = true
				}
			}
		}
		if !inScope {
			b.p.Omitted = append(b.p.Omitted, Omission{Runbook: text(r["name"]), Cause: "scope"})
			return
		}
		b.books = append(b.books, r)
	}
	for _, v := range arr(b.in.Subject["runbooks"]) {
		r := obj(v)
		m := Array{}
		for _, entry := range arr(b.live["modes"]) {
			if obj(entry)["runbook"] == r["name"] {
				m = arr(obj(entry)["modes"])
			}
		}
		appendBook(r, m)
	}
	for _, v := range arr(b.live["runbooks"]) {
		r := obj(v)
		appendBook(r, arr(r["modes"]))
	}
}
func (b *liveBuilder) pre(family, probe any, dim string, inv Object, budget any, params any) Object {
	env := Object{}
	if inv != nil {
		env = copyObject(b.env)
	}
	var invocation any
	if inv != nil {
		invocation = inv
	}
	return Object{"scheme": "pql-check-id-live-1", "family": family, "probe": probe, "runbook": nil, "step": nil, "index": nil, "earlier": Array{}, "dimension": dim, "predicate": nil, "path": nil, "invocation": invocation, "env": env, "budget_seconds": budget, "seed": b.seed, "store": b.in.Subject["store"], "bookkeeping": b.book, "origin": b.live["origin"], "base_path": b.live["base_path"], "volatile": b.volatility(inv), "parameters": params, "expected": nil}
}
func (b *liveBuilder) volatility(invs ...Object) Array {
	out := Array{}
	seen := map[string]bool{}
	for _, inv := range invs {
		if inv == nil {
			continue
		}
		var decl, ident Object
		if inv["tool"] != nil {
			decl = liveTool(b.in.Subject, inv["tool"])
			ident = Object{"tool": inv["tool"]}
		} else {
			decl = liveCommand(b.in.Subject, arr(inv["words"]))
			if decl == nil {
				continue
			}
			ident = Object{"words": decl["words"]}
		}
		enc := text(ident["tool"])
		if ident["words"] != nil {
			enc = fmtWords(arr(ident["words"]))
		}
		if seen[enc] {
			continue
		}
		seen[enc] = true
		vol := obj(decl["volatile"])
		if len(arr(vol["request"]))+len(arr(vol["response"]))+len(arr(vol["output"])) == 0 {
			continue
		}
		out = append(out, Object{"invocation": ident, "request": vol["request"], "response": vol["response"], "output": vol["output"]})
	}
	return out
}
func fmtWords(w Array) string {
	s := ""
	for _, v := range w {
		s += strconv.Quote(text(v))
	}
	return s
}
func (b *liveBuilder) append(pre Object, credit, empty bool, keys []Object) {
	if b.err != nil {
		return
	}
	rows, credit, empty := placeRows(b.in.Subject, b.in.Mode, pre, credit, empty)
	id, e := CheckID(pre)
	if e != nil {
		b.err = e
		return
	}
	r := Object{"id": id, "kind": "plain", "dimension": pre["dimension"], "record": pre["runbook"], "crediting": credit, "empty_satisfiable": empty, "asserts_emptiness": false, "precondition": nil, "declared_count": nil, "condition": nil, "condition_a": nil}
	ch := Check{Rows: rows, Mode: b.in.Mode, Scopes: append([]rulebook.Scope(nil), b.in.Scopes...), Seed: b.in.Seed, Subject: b.in.Subject, ID: id, Preimage: pre, Required: r, Keys: keys}
	ch.Behaviour, ch.Qualifying = placementBehaviour(ch)
	b.p.Checks = append(b.p.Checks, ch)
}
func (b *liveBuilder) add(f string, probe any, dim string, inv Object, budget any, params any, credit, empty bool, keys []Object) {
	if !b.in.includes(dim) {
		return
	}
	pre := b.pre(f, probe, dim, inv, budget, params)
	if f == "sync" {
		sync := obj(b.live["sync"])
		invs := []Object{}
		if probe == "run" {
			invs = append(invs, Object{"words": sync["command"]})
		}
		if probe != "run" {
			name := text(probe)
			if name == "completeness" || name == "enumeration" {
				name = "list"
			}
			if name == "nonsense" {
				name = "search"
			}
			invs = append(invs, Object{"words": obj(sync[name])["words"]})
		}
		pre["volatile"] = b.volatility(invs...)
	}
	b.append(pre, credit, empty, keys)
}
func placementBehaviour(ch Check) (string, bool) {
	credit := ch.Required["crediting"] == true
	p := ch.Preimage
	f := text(p["family"])
	probe := text(p["probe"])
	if f == "error_path" {
		return "auth_and_errors", credit && probe == "canary_bad_key"
	}
	if f == "sync" || f == "" && p["dimension"] == "idempotency" {
		return "sync", credit && (f == "" || probe != "run")
	}
	if f == "mcp" || obj(p["invocation"])["tool"] != nil && !(credit && (p["dimension"] == "response-correctness" || p["dimension"] == "completeness-signaling")) {
		return "mcp", credit && f == "mcp" && probe == "call" && intValue(obj(obj(p["parameters"])["calls"])["min"]) >= 1
	}
	if credit {
		return "response_handling", len(arr(obj(p["expected"])["reads"])) > 0
	}
	return "", false
}
func (b *liveBuilder) cliKeys(f string, probe any, inv Object, n int) []Object {
	if inv == nil {
		return nil
	}
	w := append(Array{}, arr(inv["words"])...)
	w = append(w, arr(inv["args"])...)
	keys := []Object{}
	for i := 1; i <= n; i++ {
		keys = append(keys, ProbeKey(f, probe, w, i))
	}
	return keys
}
func (b *liveBuilder) leakParameters() Object {
	creds := Array{}
	for _, v := range arr(b.live["credentials"]) {
		c := obj(v)
		creds = append(creds, Object{"env": c["env"], "location": c["location"], "secret": c["secret"]})
	}
	return Object{"credentials": creds, "floor": number(8), "key_file": b.live["key_file"], "store_max_bytes": b.live["store_max_bytes"]}
}
func (b *liveBuilder) commandAllowed(c Object) bool {
	return !writerBlocked(c) && !(DeclaredCommand(b.in.Subject, arr(c["words"]))["class"] == "destructive" && !b.in.includes("destructive-guard"))
}
func (b *liveBuilder) generated() {
	commands := append(Array{}, arr(b.in.Subject["commands"])...)
	sort.SliceStable(commands, func(i, j int) bool {
		return len(arr(obj(commands[i])["words"])) == 0 && len(arr(obj(commands[j])["words"])) != 0
	})
	declared := Array{}
	for _, v := range commands {
		if len(arr(obj(v)["words"])) > 0 {
			declared = append(declared, obj(v)["words"])
		}
	}
	canonical := map[int]string{}
	for i, words := range declared {
		encoded, err := jcs.Canonical(words)
		if err != nil {
			b.err = fmt.Errorf("discovery command canonicalization: %w", err)
			return
		}
		canonical[i] = string(encoded)
	}
	// Sort indices so canonicalization errors propagate before comparison.
	indices := make([]int, len(declared))
	for i := range indices {
		indices[i] = i
	}
	sort.Slice(indices, func(i, j int) bool { return canonical[indices[i]] < canonical[indices[j]] })
	ordered := make(Array, len(declared))
	for i, index := range indices {
		ordered[i] = declared[index]
	}
	declared = ordered
	b.add("discovery", nil, "discoverability", nil, nil, Object{"declared_count": b.in.Subject["declared_count"], "commands": declared}, true, false, []Object{ProbeKey("discovery", nil, Array{"--help"}, 1)})
	bare := DeclaredCommand(b.in.Subject, Array{})
	budget := any(number(10))
	codes := any(nil)
	if bare != nil {
		budget = bare["budget_seconds"]
		codes = bare["exit_codes"]
	}
	c := liveCommand(b.in.Subject, Array{})
	if b.commandAllowed(c) {
		inv := commandInvocation(c, Array{})
		b.add("bare", nil, "availability", inv, budget, Object{"exit_codes": codes}, true, false, b.cliKeys("bare", nil, inv, 1))
	}
	for _, spec := range []struct{ f, dim string }{{"byte_bound", "bounding"}, {"exit_codes", "execution"}, {"store_unchanged", "side-effect-integrity"}} {
		count := 0
		for _, v := range commands {
			cmd := obj(v)
			decl := liveCommand(b.in.Subject, arr(cmd["words"]))
			if cmd["class"] != "safe" && !placeholder(cmd["class"]) || !b.commandAllowed(decl) {
				continue
			}
			qualifies := spec.f == "byte_bound" && cmd["byte_bound"] != nil || spec.f == "exit_codes" && cmd["exit_codes"] != nil || spec.f == "store_unchanged" && (decl["local_writes"] == false || placeholder(decl["local_writes"]) || decl == nil)
			if !qualifies {
				continue
			}
			count++
			params := Object{}
			if spec.f == "byte_bound" {
				params["bound"] = cmd["byte_bound"]
			}
			if spec.f == "exit_codes" {
				params["exit_codes"] = cmd["exit_codes"]
			}
			inv := commandInvocation(decl, arr(cmd["words"]))
			b.add(spec.f, nil, spec.dim, inv, cmd["budget_seconds"], params, true, spec.f == "byte_bound", b.cliKeys(spec.f, nil, inv, 1))
		}
		if count == 0 {
			b.add(spec.f, nil, spec.dim, nil, nil, Object{}, true, spec.f == "byte_bound", nil)
		}
	}
	for _, v := range commands {
		cmd := obj(v)
		decl := liveCommand(b.in.Subject, arr(cmd["words"]))
		if !b.commandAllowed(decl) {
			cause := "remote_unsafe"
			if cmd["class"] == "destructive" && !b.in.includes("destructive-guard") {
				cause = "scope"
			}
			b.omit("command", "", cause, Object{"words": cmd["words"]})
			continue
		}
		if decl["remote_effect"] != "none" || obj(decl["calls"]) == nil {
			b.omit("determinism", "", "no_remote_read", Object{"words": cmd["words"]})
			continue
		}
		inv := commandInvocation(decl, arr(cmd["words"]))
		b.add("determinism", nil, "determinism", inv, nil, Object{}, true, true, b.cliKeys("determinism", nil, inv, 2))
	}
	for _, v := range commands {
		cmd := obj(v)
		decl := liveCommand(b.in.Subject, arr(cmd["words"]))
		if decl["remote_effect"] != "none" || obj(decl["calls"]) == nil || decl["prints_source"] != true || !b.commandAllowed(decl) {
			continue
		}
		inv := commandInvocation(decl, arr(cmd["words"]))
		b.add("source_label", "remote", "provenance-honesty", inv, cmd["budget_seconds"], b.live["source_field"], true, false, b.cliKeys("source_label", "remote", inv, 1))
	}
	for _, v := range commands {
		cmd := obj(v)
		decl := liveCommand(b.in.Subject, arr(cmd["words"]))
		if obj(decl["calls"]) == nil && !placeholder(decl["calls"]) || !b.commandAllowed(decl) {
			continue
		}
		for _, arm := range []string{"key_unset", "canary_bad_key", "injected_429", "injected_5xx", "closed_port"} {
			if (arm == "key_unset" || arm == "canary_bad_key") && decl["needs_credential"] != true && !placeholder(decl["needs_credential"]) {
				continue
			}
			if once(decl) && (arm == "injected_5xx" || arm == "injected_429" && b.writerRunPlaced(decl)) {
				b.omit("error_path", arm, "run_once", Object{"words": cmd["words"]})
				continue
			}
			dim := "robustness"
			if arm == "key_unset" || arm == "canary_bad_key" {
				dim = "graceful-failure"
			}
			inv := commandInvocation(decl, arr(cmd["words"]))
			keys := b.cliKeys("error_path", arm, inv, 1)
			if arm == "canary_bad_key" && !canaryPlaced(b.live) {
				b.omit("error_path", arm, "canary_form_short", Object{"words": cmd["words"]})
				keys = nil
			}
			if decl["prints_source"] == true && placeholder(b.live["source_field"]) {
				keys = nil
				b.omit("error_path", arm, "placeholder_unfilled", Object{"words": cmd["words"]})
			}
			b.add("error_path", arm, dim, inv, cmd["budget_seconds"], Object{"arm": arm, "exit_codes": cmd["exit_codes"], "fallback": decl["fallback"], "network_down": decl["network_down"]}, true, false, keys)
		}
	}
	b.mcp()
	b.sync()
}
func canaryPlaced(live Object) bool {
	for _, v := range arr(live["credentials"]) {
		c := obj(v)
		if c["secret"] != true {
			continue
		}
		form := obj(c["form"])
		n := intValue(form["length"])
		if obj(form["length"]) != nil {
			n = intValue(obj(form["length"])["min"])
		}
		n -= utf8.RuneCountInString(text(form["prefix"]))
		size := map[string]int64{"hex-lower": 16, "hex-upper": 16, "digits": 10, "alnum-lower": 36, "alnum": 62, "base64": 64, "base64url": 64, "printable": 64}[text(form["alphabet"])]
		if n < 0 || size == 0 || new(big.Int).Exp(big.NewInt(size), big.NewInt(int64(n)), nil).BitLen() < 65 {
			return false
		}
	}
	return true
}
func (b *liveBuilder) mcp() {
	m := obj(b.live["mcp"])
	if m == nil || placeholder(m) {
		if b.live["mcp"] == "none" {
			b.omit("mcp", "", "declared_none", nil)
		}
		if placeholder(b.live["mcp"]) {
			for _, spec := range []struct{ p, d string }{{"start", "availability"}, {"listing", "discoverability"}} {
				b.add("mcp", spec.p, spec.d, nil, nil, b.live["mcp"], true, false, nil)
			}
		}
		return
	}
	names := Array{}
	for _, v := range arr(m["tools"]) {
		names = append(names, obj(v)["name"])
	}
	sort.Slice(names, func(i, j int) bool { return text(names[i]) < text(names[j]) })
	start := ServerStartKey(nil, "mcp", 1)
	params := Object{"revision": m["revision"], "tools": names}
	b.add("mcp", "start", "availability", nil, nil, params, true, false, []Object{start})
	b.add("mcp", "listing", "discoverability", nil, nil, params, true, false, []Object{start})
	hints := Array{}
	for _, name := range names {
		c := liveTool(b.in.Subject, name)
		hints = append(hints, Object{"name": name, "remote_effect": c["remote_effect"], "destructive": c["destructive"]})
	}
	b.add("mcp", "hints", "discoverability", nil, nil, Object{"tools": hints}, false, false, []Object{start})
	position := 0
	for _, v := range arr(m["tools"]) {
		c := obj(v)
		if b.toolBlocked(c) {
			b.omit("mcp", "call", "remote_unsafe", Object{"tool": c["name"]})
			continue
		}
		arguments := toolArguments(c, c["arguments"])
		inv := Object{"tool": c["name"], "arguments": arguments}
		owned := once(c) && b.onceOwners["tool:"+text(c["name"])] != (onceOwner{})
		if !owned {
			position++
		}
		valid := ToolCallKey(start, c["name"], arguments, position)
		params := Object{"calls": c["calls"], "arguments": arguments, "bound": c["result_bound"]}
		b.add("mcp", "call", "execution", inv, c["budget_seconds"], params, true, false, []Object{valid})
		if c["result_bound"] != nil {
			b.add("mcp", "bounding", "bounding", inv, c["budget_seconds"], params, true, true, []Object{valid})
		}
		if c["remote_effect"] == "none" && c["invalid_arguments"] != nil {
			position++
			invalid := ToolCallKey(start, c["name"], c["invalid_arguments"], position)
			iv := Object{"tool": c["name"], "arguments": c["invalid_arguments"]}
			ip := Object{"calls": c["calls"], "arguments": c["invalid_arguments"], "bound": c["result_bound"]}
			b.add("mcp", "invalid", "graceful-failure", iv, c["budget_seconds"], ip, true, false, []Object{invalid})
			position++
			recover := ToolCallKey(start, c["name"], arguments, position)
			args := Array{c["invalid_arguments"], arguments}
			b.add("mcp", "recovers", "robustness", Object{"tool": c["name"], "arguments": args}, nil, Object{"calls": c["calls"], "arguments": args, "bound": c["result_bound"]}, true, false, []Object{invalid, recover})
		} else {
			b.omit("mcp", "invalid", "no_invalid_arguments", Object{"tool": c["name"]})
		}
	}
	output := obj(m["output_budget"])
	if output == nil {
		return
	}
	if placeholder(output) {
		b.add("mcp", "forced_budget", "completeness-signaling", nil, nil, Object{"output_budget": output}, true, false, nil)
		return
	}
	c := liveTool(b.in.Subject, output["tool"])
	if b.toolBlocked(c) || once(c) {
		b.omit("mcp", "forced_budget", "writer", Object{"tool": output["tool"]})
		return
	}
	small := 1024
	if output["unit"] == "items" {
		small = 2
	}
	keys := []Object{}
	for i := 1; i <= 3; i++ {
		args := copyObject(obj(output["arguments"]))
		if i+1 == MCPBudgetedStartOccurrence {
			if n := text(obj(output["setting"])["argument"]); n != "" {
				args[n] = number(small)
			}
		}
		keys = append(keys, ToolCallKey(ServerStartKey(nil, "mcp", i+1), output["tool"], args, 1))
	}
	b.add("mcp", "forced_budget", "completeness-signaling", Object{"tool": output["tool"], "arguments": output["arguments"]}, nil, Object{"budget": number(small), "output_budget": output}, true, false, keys)
}
func (b *liveBuilder) sync() {
	s := obj(b.live["sync"])
	if s == nil {
		b.omit("sync", "", "declared_none", nil)
		return
	}
	if placeholder(s) {
		for _, sp := range []struct{ p, d string }{{"run", "execution"}, {"list", "response-correctness"}, {"search", "response-correctness"}, {"nonsense", "response-correctness"}, {"count", "response-correctness"}, {"completeness", "completeness-signaling"}, {"enumeration", "completeness-signaling"}} {
			b.add("sync", sp.p, sp.d, nil, nil, s, sp.p == "run", false, nil)
		}
		b.storeSourceLabels()
		return
	}
	c := liveCommand(b.in.Subject, arr(s["command"]))
	if writerBlocked(c) {
		b.omit("sync", "", "remote_unsafe", Object{"words": s["command"]})
		return
	}
	if once(c) && b.writerRunPlaced(c) {
		b.omit("sync", "", "run_once", Object{"words": s["command"]})
		b.omit("source_label", "store", "run_once", nil)
		return
	}
	params := copyObject(s)
	if comp := obj(s["seed_records"]); comp != nil {
		fixed, e := b.in.computation(comp)
		if e != nil {
			b.err = e
			return
		}
		params["seed_records"] = fixed
	}
	run := commandInvocation(c, arr(s["command"]))
	keys := b.cliKeys("sync", "run", run, 1)
	b.add("sync", "run", "execution", nil, nil, params, true, false, keys)
	list := obj(s["list"])
	listWords := append(Array{}, arr(list["words"])...)
	listWords = append(listWords, arr(list["store_only_args"])...)
	lk := ProbeKey("sync", "list", listWords, 1)
	for _, sp := range []struct{ p, d string }{{"list", "response-correctness"}, {"search", "response-correctness"}, {"nonsense", "response-correctness"}, {"count", "response-correctness"}, {"completeness", "completeness-signaling"}, {"enumeration", "completeness-signaling"}} {
		if (sp.p == "search" || sp.p == "nonsense") && s["search"] == "absent" || sp.p == "count" && s["count"] == "absent" {
			b.omit("sync", sp.p, "declared_absent", nil)
			continue
		}
		if sp.p == "nonsense" && obj(s["search"])["empty_on_no_match"] != true {
			continue
		}
		if sp.p == "enumeration" && s["enumeration"] == nil {
			continue
		}
		credit := s["requests"] != "not_pinned"
		if sp.p == "completeness" {
			credit = subject.EffectiveSyncMarker(b.live, s) != nil || s["enumeration"] != nil
		}
		if sp.p == "enumeration" {
			credit = s["enumeration"] != nil
		}
		keys := []Object{lk}
		if sp.p == "count" {
			d := obj(s["count"])
			w := append(Array{}, arr(d["words"])...)
			w = append(w, arr(d["store_only_args"])...)
			keys = []Object{ProbeKey("sync", "count", w, 1)}
		}
		if sp.p == "search" || sp.p == "nonsense" {
			keys = nil
		}
		if sp.p == "enumeration" {
			keys = []Object{EnumerationKey("before", 1), EnumerationKey("after", 1), lk}
		}
		b.add("sync", sp.p, sp.d, nil, nil, params, credit, false, keys)
	}
	b.storeSourceLabels()
}

func (b *liveBuilder) storeSourceLabels() {
	for _, v := range arr(b.in.Subject["commands"]) {
		cmd := obj(v)
		decl := liveCommand(b.in.Subject, arr(cmd["words"]))
		if decl["remote_effect"] != "none" || obj(decl["calls"]) == nil || decl["prints_source"] != true || decl["network_down"] != "store" || !b.commandAllowed(decl) {
			continue
		}
		inv := commandInvocation(decl, arr(cmd["words"]))
		b.add("source_label", "store", "provenance-honesty", inv, cmd["budget_seconds"], b.live["source_field"], true, false, b.cliKeys("source_label", "store", inv, 1))
	}
}
func (b *liveBuilder) authored() {
	for _, rv := range b.books {
		r := obj(rv)
		earlier := Array{}
		book := Runbook{}
		toolPos := 0
		start := ServerStartKey(r["name"], nil, 1)
		for si, sv := range arr(r["steps"]) {
			st := obj(sv)
			call := obj(st["call"])
			var inv Object
			var k Object
			if call["tool"] != nil {
				c := liveTool(b.in.Subject, call["tool"])
				args := toolArguments(c, call["arguments"])
				inv = Object{"tool": call["tool"], "arguments": args}
				toolPos++
				k = ToolCallKey(start, call["tool"], args, toolPos)
			} else {
				w := arr(st["words"])
				if call != nil {
					w = arr(call["words"])
				}
				args := Array{}
				if f := obj(liveCommand(b.in.Subject, w)["per_grade_arg"])["flag"]; f != nil {
					args = append(args, text(f)+"={PER_GRADE}")
				}
				inv = Object{"words": w, "args": args}
				k = LiveStepKey(b.in.Subject, r["name"], st["name"], si+1, append(append(Array{}, w...), args...))
			}
			step := Step{BudgetSeconds: st["budget_seconds"], Key: k, OfflineArgs: Array{}, Env: obj(b.live["env"])}
			ids := Array{}
			for ci, cv := range arr(st["checks"]) {
				ch := obj(cv)
				dim := text(ch["dimension"])
				pred := text(ch["predicate"])
				expected := obj(ch["expected"])
				ex := Object{"precondition": nil, "reads": Array{}}
				for _, src := range []struct {
					name  string
					value Object
				}{{"expected", expected}, {"precondition", obj(ch["precondition"])}} {
					if src.value == nil {
						continue
					}
					comp := obj(src.value["computation"])
					if comp == nil {
						if src.name == "expected" {
							ex["literal"] = src.value["literal"]
						}
						continue
					}
					fixed, e := b.in.computation(comp)
					if e != nil {
						b.err = e
						return
					}
					reads := arr(comp["reads"])
					if reads == nil {
						reads = Array{}
					}
					if src.name == "expected" {
						ex["computation"] = fixed
						ex["reads"] = reads
					} else {
						fixed["reads"] = reads
						ex["precondition"] = Object{"computation": fixed}
					}
				}
				trunc := any(false)
				if ch["expects_truncation"] != nil {
					trunc = ch["expects_truncation"]
				}
				pre := b.pre(nil, nil, dim, inv, st["budget_seconds"], Object{"exit_codes": ch["exit_codes"], "expects_truncation": trunc, "compares": ch["compares"]})
				pre["runbook"] = r["name"]
				pre["step"] = st["name"]
				pre["index"] = number(ci)
				pre["earlier"] = append(Array{}, earlier...)
				pre["predicate"] = pred
				pre["path"] = ch["path"]
				pre["expected"] = ex
				invs := []Object{inv}
				for _, name := range arr(obj(ch["compares"])["steps"]) {
					for _, v := range arr(r["steps"]) {
						other := obj(v)
						if other["name"] == name {
							call := obj(other["call"])
							if call == nil {
								call = Object{"words": other["words"]}
							}
							invs = append(invs, call)
						}
					}
				}
				pre["volatile"] = b.volatility(invs...)
				id, e := CheckID(pre)
				if e != nil {
					b.err = e
					return
				}
				ids = append(ids, id)
				if !b.in.includes(dim) {
					step.Outside = append(step.Outside, id)
					continue
				}
				creditStep := copyObject(st)
				if call != nil {
					creditStep["words"] = call["words"]
				}
				creditBook := copyObject(r)
				creditSteps := Array{}
				for _, sv := range arr(r["steps"]) {
					other := copyObject(obj(sv))
					if c := obj(other["call"]); c != nil {
						other["words"] = c["words"]
					}
					creditSteps = append(creditSteps, other)
				}
				creditBook["steps"] = creditSteps
				credit := credits(b.in.Subject, creditBook, creditStep, ch)
				if dim == "idempotency" {
					credit = liveIdempotencyCredit(b.in.Subject, r, ch)
				}
				if dim == "determinism" {
					credit = liveDeterminismCredit(b.in.Subject, r, st, ch)
				}
				if pred == "request_equals" || pred == "request_sequence" {
					credit = dim == "flag-conformance" && inv["tool"] == nil
				}
				if (dim == "determinism" || dim == "idempotency") && ch["compares"] == nil {
					credit = false
				}
				for _, reads := range []Array{arr(ex["reads"]), arr(obj(obj(ex["precondition"])["computation"])["reads"])} {
					if len(reads) == 0 {
						continue
					}
					if dim == "response-correctness" {
						credit = credit && b.pinsReads(r, st["name"], reads)
					}
					if dim == "completeness-signaling" {
						decl := liveCommand(b.in.Subject, arr(inv["words"]))
						if inv["tool"] != nil {
							decl = liveTool(b.in.Subject, inv["tool"])
						}
						credit = credit && decl["end_marker"] != nil && containsName(reads, st["name"])
					}
				}
				empty := pred == "stdout_not_contains" || pred == "stdout_bytes_at_most" || pred == "row_count" && expected["computation"] != nil || ch["compares"] != nil
				step.Required = append(step.Required, len(b.p.Checks))
				b.append(pre, credit, empty, []Object{k})
				if pred == "stdout_empty" || pred == "row_count" && zero(expected["literal"]) {
					last := &b.p.Checks[len(b.p.Checks)-1]
					last.Required["asserts_emptiness"] = true
					last.Required["precondition"] = "precondition computation printed true"
				}
			}
			earlier = append(earlier, ids...)
			book.Steps = append(book.Steps, step)
		}
		required := false
		for _, st := range book.Steps {
			if len(st.Required) > 0 {
				required = true
			}
		}
		if required {
			b.p.Runbooks = append(b.p.Runbooks, book)
		}
	}
}
func (b *liveBuilder) pinsReads(r Object, own any, reads Array) bool {
	for _, name := range reads {
		if name != own {
			return false
		}
		found := false
		for _, sv := range arr(r["steps"]) {
			step := obj(sv)
			if step["name"] != name {
				continue
			}
			for _, cv := range arr(step["checks"]) {
				c := obj(cv)
				if c["predicate"] == "request_sequence" {
					call := obj(step["call"])
					words := arr(step["words"])
					if call != nil {
						words = arr(call["words"])
					}
					decl := liveCommand(b.in.Subject, words)
					if call["tool"] != nil {
						decl = liveTool(b.in.Subject, call["tool"])
					}
					literal := obj(obj(c["expected"])["literal"])
					found = found || literal["paging"] != nil || len(arr(decl["links"])) == 0 && decl["end_marker"] == nil
				}
			}
		}
		if !found {
			return false
		}
	}
	return len(reads) > 0
}

// shareOnce maps every stream-only generated check to the writer's chosen run.
// The ids stay check-specific; no new invocation is invented for the reader.
func (b *liveBuilder) shareOnce() {
	for _, v := range arr(obj(b.live["mcp"])["tools"]) {
		c := obj(v)
		if !once(c) {
			continue
		}
		var chosen Object
		for _, r := range b.p.Runbooks {
			if b.runbookExcluded(r) {
				continue
			}
			for _, st := range r.Steps {
				if st.Key["kind"] == "tool_call" && st.Key["tool"] == c["name"] {
					chosen = st.Key
					break
				}
			}
			if chosen != nil {
				break
			}
		}
		if chosen != nil {
			for i := range b.p.Checks {
				ch := &b.p.Checks[i]
				if ch.Preimage["family"] == "mcp" && obj(ch.Preimage["invocation"])["tool"] == c["name"] && (ch.Preimage["probe"] == "call" || ch.Preimage["probe"] == "bounding") {
					ch.Keys = []Object{chosen}
				}
			}
		}
	}

	for _, v := range arr(b.live["commands"]) {
		c := obj(v)
		if !once(c) {
			continue
		}
		var chosen Object
		for _, r := range b.p.Runbooks {
			if b.runbookExcluded(r) {
				continue
			}
			for _, st := range r.Steps {
				if st.Key["kind"] == "step" && same(DeclaredCommand(b.in.Subject, arr(st.Key["words"]))["words"], c["words"]) {
					chosen = st.Key
					break
				}
			}
			if chosen != nil {
				break
			}
		}
		if chosen == nil {
			for _, ch := range b.p.Checks {
				if ch.Preimage["family"] == "bare" || ch.Preimage["family"] == "byte_bound" || ch.Preimage["family"] == "exit_codes" || ch.Preimage["family"] == "store_unchanged" || ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" {
					if (same(obj(ch.Preimage["invocation"])["words"], c["words"]) || ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" && same(obj(b.live["sync"])["command"], c["words"])) && len(ch.Keys) > 0 {
						chosen = ch.Keys[0]
						break
					}
				}
			}
		}
		if chosen == nil {
			continue
		}
		for i := range b.p.Checks {
			ch := &b.p.Checks[i]
			if same(obj(ch.Preimage["invocation"])["words"], c["words"]) || ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" && same(obj(b.live["sync"])["command"], c["words"]) {
				switch ch.Preimage["family"] {
				case "bare", "byte_bound", "exit_codes", "store_unchanged":
					ch.Keys = []Object{chosen}
				}
			}
		}
	}
}

func (b *liveBuilder) onceIdentity(st Object) string {
	call := obj(st["call"])
	if call["tool"] != nil {
		if once(liveTool(b.in.Subject, call["tool"])) {
			return "tool:" + text(call["tool"])
		}
		return ""
	}
	w := arr(st["words"])
	if call != nil {
		w = arr(call["words"])
	}
	c := liveCommand(b.in.Subject, w)
	if once(c) {
		return "command:" + fmtWords(arr(c["words"]))
	}
	return ""
}

type onceOwner struct {
	book, step string
}

func (b *liveBuilder) reserveOnce() {
	b.onceOwners = map[string]onceOwner{}
	selected := Array{}
	for _, rv := range b.books {
		r := obj(rv)
		local := map[string]onceOwner{}
		inScope := false
		steps := Array{}
		cut := false
		for _, sv := range arr(r["steps"]) {
			st := obj(sv)
			identity := b.onceIdentity(st)
			if cut || identity != "" && (b.onceOwners[identity] != (onceOwner{}) || local[identity] != (onceOwner{})) {
				cut = true
				b.p.Omitted = append(b.p.Omitted, Omission{Runbook: text(r["name"]), Cause: "run_once", Target: Object{"step": st["name"]}})
				continue
			}
			steps = append(steps, st)
			if identity != "" {
				local[identity] = onceOwner{text(r["name"]), text(st["name"])}
			}
			for _, cv := range arr(st["checks"]) {
				if b.in.includes(text(obj(cv)["dimension"])) {
					inScope = true
				}
			}
		}
		// No retained check needs the prefix, so it cannot reserve a writer.
		if !inScope {
			b.p.Omitted = append(b.p.Omitted, Omission{Runbook: text(r["name"]), Cause: "run_once"})
			continue
		}
		r = copyObject(r)
		r["steps"] = steps
		if !b.bookExcluded(r) {
			for identity, owner := range local {
				b.onceOwners[identity] = owner
			}
		}
		selected = append(selected, r)
	}
	b.books = selected
}

// LiveNeedsCredential reads QL21's declaration for a CLI invocation or tool.
func LiveNeedsCredential(subject, preimage Object) bool {
	inv := obj(preimage["invocation"])
	if inv == nil {
		// Server starts select the union of their tools' credential needs (QL21).
		if preimage["family"] == "mcp" {
			return MCPStartNeedsCredential(subject, ServerStartKey(nil, "mcp", 1))
		}
		panic(&Fault{Rule: "QL8", Cause: "live credential invocation is null"})
	}
	if inv["tool"] != nil {
		return liveTool(subject, inv["tool"])["needs_credential"] == true
	}
	return LiveCommandNeedsCredential(subject, arr(inv["words"]))
}

// writerRunPlaced excludes the canary arm, which never performs the write.
func (b *liveBuilder) writerRunPlaced(c Object) bool {
	if b.onceOwners["command:"+fmtWords(arr(c["words"]))] != (onceOwner{}) {
		return true
	}
	for _, ch := range b.p.Checks {
		if same(obj(ch.Preimage["invocation"])["words"], c["words"]) && len(ch.Keys) > 0 {
			switch ch.Preimage["family"] {
			case "bare", "byte_bound", "exit_codes", "store_unchanged":
				return true
			case "error_path":
				if ch.Preimage["probe"] == "injected_429" || ch.Preimage["probe"] == "injected_5xx" {
					return true
				}
			}
		}
	}
	return false
}

// CanaryBadKeyPlaced reports QL49's declaration-only entropy condition.
func CanaryBadKeyPlaced(subject Object) bool { return canaryPlaced(obj(subject["live"])) }

// LiveCommandNeedsCredential selects QL21 credentials for the actual command,
// including the distinct store commands a sync family invokes (QL52).
func LiveCommandNeedsCredential(subject Object, words Array) bool {
	return liveCommand(subject, words)["needs_credential"] == true
}

// bookExcluded leaves the book available for exclusion evidence, but prevents
// it from reserving the invocation shared by a run-once writer.
func (b *liveBuilder) bookExcluded(book Object) bool {
	for _, value := range arr(book["steps"]) {
		step := obj(value)
		call := obj(step["call"])
		if call["tool"] != nil {
			if excluded(liveTool(b.in.Subject, call["tool"])) {
				return true
			}
		} else {
			words := arr(step["words"])
			if call != nil {
				words = arr(call["words"])
			}
			if excluded(liveCommand(b.in.Subject, words)) {
				return true
			}
		}
	}
	return false
}

func (b *liveBuilder) runbookExcluded(book Runbook) bool {
	for _, step := range book.Steps {
		name := step.Key["runbook"]
		if step.Key["kind"] == "tool_call" {
			name = obj(step.Key["start"])["runbook"]
		}
		for _, value := range b.books {
			source := obj(value)
			if source["name"] == name {
				return b.bookExcluded(source)
			}
		}
	}
	return false
}
