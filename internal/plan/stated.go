package plan

import (
	"math/big"
	"sort"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// StatedInput supplies the immutable copies and approval inputs. It performs no
// filesystem work, generates no nonce, and never reads a credential value.
type StatedInput struct {
	Steering                  SteeringPlanInput
	Request, Nonce            string
	SubjectBytes              []byte
	BinaryDigest, RelayDigest string
	MCPDigest                 any
	RecordTo                  any
}

func intValue(v any) int {
	n, ok := v.(strictjson.Number)
	if !ok {
		return 0
	}
	r, ok := new(big.Rat).SetString(string(n))
	if !ok || !r.IsInt() || !r.Num().IsInt64() {
		return 0
	}
	return int(r.Num().Int64())
}
func decimal(s string) *big.Rat {
	v, ok := new(big.Rat).SetString(s)
	if !ok {
		return new(big.Rat)
	}
	return v
}
func decimalText(r *big.Rat) string {
	// Inputs are finite decimal strings and whole-number multipliers, so the
	// denominator has only factors 2 and 5. Find an exact terminating spelling.
	d := new(big.Int).Set(r.Denom())
	two, five := big.NewInt(2), big.NewInt(5)
	a, c := 0, 0
	rem := new(big.Int)
	for {
		q := new(big.Int)
		q.QuoRem(d, two, rem)
		if rem.Sign() != 0 {
			break
		}
		d = q
		a++
	}
	for {
		q := new(big.Int)
		q.QuoRem(d, five, rem)
		if rem.Sign() != 0 {
			break
		}
		d = q
		c++
	}
	if c > a {
		a = c
	}
	s := r.FloatString(a)
	if strings.Contains(s, ".") {
		s = strings.TrimRight(strings.TrimRight(s, "0"), ".")
	}
	return s
}
func costTimes(s string, n int) *big.Rat {
	return new(big.Rat).Mul(decimal(s), new(big.Rat).SetInt64(int64(n)))
}

// StatedPlan implements QL26 over declarations and the placed required set.
// The returned object is the complete canonicalizable approval document.
func (p Plan) StatedPlan(in StatedInput) (Object, error) {
	s := p.input.Subject
	live := obj(s["live"])
	if !p.input.Mode.IsLive() {
		return nil, &Fault{"QL26", "stated plan requires live declarations"}
	}
	if in.Request != "grade" && in.Request != "anchor" {
		return nil, &Fault{"QL26", "unknown request"}
	}
	for _, v := range []any{s["binary"], live["cost_unit"]} {
		if placeholder(v) {
			return nil, &Fault{"QL26", "unpriced declaration"}
		}
	}
	creds := Array{}
	for _, v := range arr(live["credentials"]) {
		c := obj(v)
		if placeholder(c["env"]) {
			return nil, &Fault{"QL26", "credential name unfilled"}
		}
		creds = append(creds, Object{"env": c["env"], "location": c["location"]})
	}
	computations, declared, err := p.approvalFiles()
	if err != nil {
		return nil, err
	}
	var seed any
	if s["seed"] != nil {
		if placeholder(s["seed"]) {
			seed = nil
		} else {
			seed, err = SeedDigest(p.input.Seed)
			if err != nil {
				return nil, err
			}
		}
	}
	entries := Array{}
	m := obj(live["mcp"])
	all := append(Array{}, arr(live["commands"])...)
	all = append(all, arr(m["tools"])...)
	highest := "0"
	toolHighest := "0"
	total := 0
	cost := new(big.Rat)
	canaryNotice, writeNotice := false, false
	for _, ch := range p.Checks {
		if ch.Preimage["family"] == "error_path" && ch.Preimage["probe"] == "canary_bad_key" {
			canaryNotice = true

		}
	}
	basic := false
	for _, av := range arr(live["credentials"]) {
		a := obj(av)
		l := obj(a["location"])
		for _, bv := range arr(live["credentials"]) {
			b := obj(bv)
			r := obj(b["location"])
			if a["secret"] == false && b["secret"] == true && a["part_of"] == b["env"] && strings.EqualFold(text(l["header"]), "Authorization") && strings.EqualFold(text(r["header"]), "Authorization") && l["scheme"] == "Basic" && r["scheme"] == "Basic" {
				basic = true
			}
		}
	}
	var basicFirst any
	if basic {
		for _, ch := range p.Checks {
			pre := ch.Preimage
			if pre["family"] == "error_path" && pre["probe"] == "canary_bad_key" && len(ch.Keys) > 0 {
				c := liveCommand(s, arr(obj(pre["invocation"])["words"]))
				if p.commandRunnable(c, false) && c["calls"] != nil {
					basicFirst = c["words"]
					break
				}
			}
		}
	}
	basicUsed := false
	for ai, v := range all {
		c := obj(v)
		tool := ai >= len(arr(live["commands"]))
		if placeholder(c["calls"]) || placeholder(c["cost_per_call"]) {
			return nil, &Fault{"QL26", "unpriced declaration"}
		}
		price := text(c["cost_per_call"])
		if decimal(price).Cmp(decimal(highest)) > 0 {
			highest = price
		}
		if tool && decimal(price).Cmp(decimal(toolHighest)) > 0 {
			toolHighest = price
		}
		if excluded(c) {
			price = "0"
		}
		target := Object{"words": c["words"]}
		if tool {
			target = Object{"tool": c["name"]}
		}
		count, bad, retries, forced := 0, 0, 0, 0
		seen := map[string]bool{}
		for _, ch := range p.Checks {
			pre := ch.Preimage
			inv := obj(pre["invocation"])
			matches := false
			if tool {
				matches = inv["tool"] == c["name"]
			} else if inv["words"] != nil {
				matches = same(DeclaredCommand(s, arr(inv["words"]))["words"], c["words"])
			}
			f, probe := text(pre["family"]), text(pre["probe"])
			if f == "sync" && probe == "run" && !tool {
				matches = same(obj(live["sync"])["command"], c["words"])
			}
			if !matches {
				continue
			}
			if f == "error_path" {
				if c["prints_source"] == true && placeholder(live["source_field"]) {
					continue
				}
				switch probe {
				case "canary_bad_key":
					if p.commandRunnable(c, tool) && canaryPlaced(live) && (!basic || !basicUsed && same(c["words"], basicFirst)) {
						bad = 1
						if basic {
							basicUsed = true
						}
					}
					continue
				case "key_unset", "closed_port":
					continue
				case "injected_429", "injected_5xx":
					retries++
				}
			}
			if f == "source_label" && probe == "store" {
				continue
			}
			if f == "mcp" && probe == "bounding" {
				continue
			}
			if f == "mcp" && probe == "forced_budget" {
				forced = 3 * intValue(obj(c["calls"])["max"])
				continue
			}
			n := 1
			if f == "determinism" {
				n = 2
			}
			if f == "sync" && probe != "run" {
				continue
			}
			// Shared stream checks and multiple checks of a step count one run.
			if len(ch.Keys) > 0 {
				fresh := 0
				for _, k := range ch.Keys {
					if k["kind"] == "server_start" || k["computation"] != nil {
						continue
					}
					bytes, e := jcs.Canonical(k)
					if e != nil {
						return nil, e
					}
					id := string(bytes)
					if !seen[id] {
						fresh++
						seen[id] = true
					}
				}
				if f == "mcp" && probe == "recovers" {
					n = fresh
				} else if pre["runbook"] != nil || once(c) {
					n = fresh
				}
			}
			count += n
		}
		// Authored setup steps run even when none of their checks is in scope.
		for _, book := range p.Runbooks {
			for _, step := range book.Steps {
				key := step.Key
				matches := tool && key["kind"] == "tool_call" && key["tool"] == c["name"]
				if !tool && key["words"] != nil {
					matches = same(DeclaredCommand(s, arr(key["words"]))["words"], c["words"])
				}
				if !matches {
					continue
				}
				bytes, err := jcs.Canonical(key)
				if err != nil {
					return nil, err
				}
				id := string(bytes)
				if !seen[id] {
					count++
					seen[id] = true
				}
			}
		}
		if !p.commandRunnable(c, tool) || c["calls"] == nil {
			count, bad, retries, forced = 0, 0, 0, 0
		}
		runs := 0
		if c["remote_effect"] == "writes" {
			runs = count
			if once(c) && runs > 0 {
				runs = 1
			}
			if runs > 0 {
				writeNotice = true
			}
		}
		maximum := intValue(obj(c["calls"])["max"])
		if excluded(c) {
			maximum = 0
		}
		calls := count*maximum + bad + forced
		entryCost := costTimes(price, calls)
		total += calls
		cost.Add(cost, entryCost)
		var perStart any
		if tool {
			perStart = m["calls_per_start"]
			perStart = number(intValue(obj(perStart)["max"]))
		}
		entries = append(entries, Object{"target": target, "invocations": number(count), "remote_write_runs": number(runs), "max_calls_per_invocation": number(maximum), "calls_per_start": perStart, "bad_key_calls": number(bad), "forwarded_retries": number(retries), "forced_budget_calls": number(forced), "cost_per_call": price, "max_calls": number(calls), "max_cost": decimalText(entryCost)})
	}
	starts := 0
	if m != nil && !placeholder(m) && p.input.includes("availability") {
		starts = 1
		if output := obj(m["output_budget"]); output != nil && !placeholder(output) {
			c := liveTool(s, output["tool"])
			for _, ch := range p.Checks {
				if ch.Preimage["family"] == "mcp" && ch.Preimage["probe"] == "forced_budget" && !excluded(c) && p.commandRunnable(c, true) {
					starts += 3
					break
				}
			}
		}
		for _, r := range p.Runbooks {
			for _, st := range r.Steps {
				if st.Key["kind"] == "tool_call" {
					starts++
					break
				}
			}
		}
		if m["revision"] == nil {
			starts *= 2
		}
	}
	serverCalls := starts * intValue(obj(m["calls_per_start"])["max"])
	total += serverCalls
	cost.Add(cost, costTimes(toolHighest, serverCalls))
	enumerations, pages := 0, 0
	sync := obj(live["sync"])
	if e := obj(sync["enumeration"]); e != nil {
		for _, ch := range p.Checks {
			if ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "enumeration" && p.commandRunnable(liveCommand(s, arr(sync["command"])), false) {
				enumerations = 2
				pages = 2 * intValue(e["max_pages"])
				break
			}
		}
	}
	total += pages
	cost.Add(cost, costTimes(text(liveCommand(s, arr(sync["command"]))["cost_per_call"]), pages))
	notices := Array{}
	if p.input.includes("availability") {
		notices = append(notices, "discovery_no_upstream")
	}
	notices = append(notices, "stop_other_users")
	if canaryNotice {
		notices = append(notices, "canary_failed_login")
	}
	if writeNotice {
		notices = append(notices, "remote_writes")
	}
	scope := Array{}
	if p.input.includes("availability") {
		scope = append(scope, "conformance")
	}
	if p.input.includes("destructive-guard") {
		scope = append(scope, "destructive")
	}
	document := Object{"plan_version": "3", "request": in.Request, "mode": "live", "scope": scope, "origin": live["origin"], "base_path": live["base_path"], "credentials": creds, "digests": Object{"subject_file": hash(in.SubjectBytes), "binary": in.BinaryDigest, "relay": in.RelayDigest, "mcp_executable": in.MCPDigest, "seed": seed, "computations": computations, "declared_files": declared}, "nonce": in.Nonce, "record_to": in.RecordTo, "invocations": entries, "server_starts": Object{"count": number(starts), "max_calls": number(serverCalls)}, "enumerations": Object{"count": number(enumerations), "max_pages": number(pages)}, "totals": Object{"calls": number(total), "cost": decimalText(cost), "unit": live["cost_unit"]}, "worst_case": Object{"calls": number(65536), "cost": decimalText(costTimes(highest, 65536))}, "notices": notices}
	exclusions, gaps := Array{}, Array{}
	if p.input.includes("availability") || p.input.includes("destructive-guard") {
		for _, ex := range p.Exclusions {
			exclusions = append(exclusions, Object{"entry": ex.Entry, "reason": ex.Reason})
		}
		for _, ch := range p.Checks {
			if ch.Preimage["family"] == "exclusion" {
				gaps = append(gaps, ch.Preimage["dimension"])
			}
		}
	}
	document["exclusions"], document["gaps"] = exclusions, gaps
	if p.input.includes("steering") {
		scope = append(scope, "steering")
		document["scope"] = scope
		block, err := p.statedSteering(in.Steering)
		if err != nil {
			return nil, err
		}
		document["steering"] = block
		if len(arr(block["writers"])) > 0 && !writeNotice {
			notices = append(notices, "remote_writes")
		}
		if in.Steering.Agent == "claude-code" {
			notices = append(notices, "steering_trials_spend", "steering_data_to_model")
		}
		document["notices"] = notices
	}
	return document, nil
}

// PlanDigest is the approval digest of the whole canonical document, nonce included.
func PlanDigest(document Object) (string, error) { return jcs.Digest(document) }
func (p Plan) approvalFiles() (Array, Array, error) {
	executables, files := map[string]bool{}, map[string]bool{}
	visit := func(comp Object) {
		if argv := arr(comp["argv"]); len(argv) > 0 {
			if name := text(argv[0]); !strings.HasPrefix(name, "/") {
				executables[name] = true
			}
			for _, n := range arr(comp["declared_files"]) {
				files[text(n)] = true
			}
		}
	}
	for _, field := range []string{"runbooks", "live"} {
		if field == "runbooks" {
			for _, rv := range arr(p.input.Subject[field]) {
				for _, sv := range arr(obj(rv)["steps"]) {
					for _, cv := range arr(obj(sv)["checks"]) {
						ch := obj(cv)
						visit(obj(obj(ch["expected"])["computation"]))
						visit(obj(obj(ch["precondition"])["computation"]))
					}
				}
			}
		} else {
			l := obj(p.input.Subject["live"])
			visit(obj(obj(l["sync"])["seed_records"]))
			for _, rv := range arr(l["runbooks"]) {
				for _, sv := range arr(obj(rv)["steps"]) {
					for _, cv := range arr(obj(sv)["checks"]) {
						ch := obj(cv)
						visit(obj(obj(ch["expected"])["computation"]))
						visit(obj(obj(ch["precondition"])["computation"]))
					}
				}
			}
		}
	}
	result := func(paths map[string]bool) (Array, error) {
		names := []string{}
		for name := range paths {
			names = append(names, name)
		}
		sort.Strings(names)
		out := Array{}
		for _, n := range names {
			d, ok := p.input.FileDigests[n]
			if !ok {
				data, found := p.input.Files[n]
				if !found {
					return nil, &Fault{"QL26", "missing approval file digest"}
				}
				d = hash(data)
			}
			out = append(out, d)
		}
		return out, nil
	}
	comp, e := result(executables)
	if e != nil {
		return nil, nil, e
	}
	decl, e := result(files)
	return comp, decl, e
}

// DecimalProduct exposes no rounding: a decimal cost times a whole count.
func DecimalProduct(value string, count int) string { return decimalText(costTimes(value, count)) }

func (p Plan) commandRunnable(c Object, tool bool) bool {
	if !liveRunnable(c) || excluded(c) {
		return false
	}
	if tool {
		return true
	}
	d := DeclaredCommand(p.input.Subject, arr(c["words"]))
	return d != nil && !placeholder(d["class"]) && !placeholder(d["writes"])
}
