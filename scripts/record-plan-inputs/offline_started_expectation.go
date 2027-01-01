package main

import (
	"crypto/sha256"
	"fmt"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// OfflineStartedCalls derives QT6's exact call set from case inputs and the
// synthetic program's recordings. required is input.json's required
// set, never a set returned by the engine. It intentionally reads no evidence,
// case.invocations, expected outcomes, plans, or collection implementation.
func OfflineStartedCalls(c Case, subject, input, preimages, behaviour map[string]any, baselines ...map[string]any) ([]any, error) {
	// QR22: a grade refused for a foreign offline baseline starts nothing.
	// An anchor deliberately continues without that baseline. This examines
	// the supplied baseline document, never the case's expected refusal.
	if c.Kind == "judge-checked" && c.Input.Mode == "offline" && c.Input.Request != "anchor" && c.Input.Baseline != nil {
		if len(baselines) != 1 {
			return nil, fmt.Errorf("named baseline must be supplied for call expectation")
		}
		foreign, err := startedForeignBaseline(baselines[0])
		if err != nil {
			return nil, err
		}
		if foreign {
			return []any{}, nil
		}
	}

	calls, err := OfflineDiscoveryCalls(c, subject, behaviour)
	if err != nil || len(calls) == 0 {
		return calls, err
	}
	o := startedOracle{subject: subject, runs: map[string]map[string]any{}, help: map[string]oracleHelp{}}
	for _, v := range oracleArray(behaviour["invocations"]) {
		inv := oracleObject(v)
		run := oracleObject(inv["run"])
		if run != nil {
			o.runs[oracleKey(inv["key"])] = run
		}
	}
	// QD4/QD5: a missing declaration suppresses generated calls only if the
	// whole discovery walk was readable and did not reach a QD2 bound.
	found := map[string]bool{oracleKey([]any{}): true}
	readable := true
	for _, v := range calls {
		key := oracleObject(v)
		words := oracleArray(key["words"])
		command := words[:len(words)-1]
		run, e := o.run(key)
		if e != nil {
			return nil, e
		}
		text, e := startedStream(run, "stdout")
		if e != nil {
			return nil, e
		}
		if fmt.Sprint(oracleObject(run["stdout"])["bytes"]) == "0" {
			text, e = startedStream(run, "stderr")
		}
		if e != nil {
			return nil, e
		}
		ok := startedExit(run, []any{0}) && len(text) > 0 && oracleObject(run["stdout"])["cut"] != true && oracleObject(run["stderr"])["cut"] != true
		section := false
		for _, line := range strings.Split(text, "\n") {
			section = section || line == "COMMANDS:" || line == "Commands:" || line == "SUBCOMMANDS:" || strings.HasSuffix(line, " Commands:")
		}
		if !section {
			for _, v := range oracleArray(subject["commands"]) {
				longer := oracleArray(oracleObject(v)["words"])
				if len(longer) > len(command) && slices.Equal(longer[:len(command)], command) {
					ok = false
				}
			}
		}
		state := "not_read"
		if ok {
			state = "read"
		}
		h := oracleHelp{state: state}
		// QS15: aliases and hidden/help/completion names count as known names,
		// even though QD2 never descends into them.
		inSection := false
		for _, line := range strings.Split(text, "\n") {
			if line == "" || line[0] != ' ' {
				inSection = line == "COMMANDS:" || line == "Commands:" || line == "SUBCOMMANDS:" || strings.HasSuffix(line, " Commands:")
				continue
			}
			if !inSection {
				continue
			}
			for _, field := range strings.Fields(line) {
				for _, name := range strings.Split(field, ",") {
					if name != "" {
						h.names = append(h.names, name)
					}
				}
				if !strings.HasSuffix(field, ",") {
					break
				}
			}
		}
		o.help[oracleKey(command)] = h
		readable = readable && ok
		found[oracleKey(command)] = true
		// QD2: an unvisited child implies that a bound stopped the walk.
		for _, child := range offlineDiscoveryChildren(text) {
			target := append(slices.Clone(command), child)
			asked := false
			for _, other := range calls {
				w := oracleArray(oracleObject(other)["words"])
				if slices.Equal(w[:len(w)-1], target) {
					asked = true
					break
				}
			}
			if !asked {
				readable = false
			}
		}
	}
	missing := false
	for _, v := range oracleArray(subject["commands"]) {
		missing = missing || !found[oracleKey(oracleObject(v)["words"])]
	}
	qd4 := readable && missing
	// QS5: discovery alone is independent of placeholder seed/store values.
	if startedPlaceholder(subject["seed"]) || startedPlaceholder(subject["store"]) {
		return calls, nil
	}
	required := map[string]bool{}
	for _, v := range oracleArray(input["required"]) {
		id := oracleString(oracleObject(v)["id"])
		required[id] = true
	}
	ids := slices.Sorted(func(yield func(string) bool) {
		for id := range required {
			if !yield(id) {
				return
			}
		}
	})
	// QT5 keys name subject invocations and computations. QH24's engine
	// self-control has no subject key; QP9's comparison control appends bytes
	// without launching a program. QP15/QP20's invocation controls are below.
	for _, id := range ids {
		pre := oracleObject(preimages[id])
		if pre == nil {
			return nil, fmt.Errorf("required preimage missing: %s", id)
		}
		if pre["probe"] == nil || pre["probe"] == "discovery" || qd4 {
			continue
		}
		needed, e := o.generated(pre)
		if e != nil {
			return nil, e
		}
		if !o.local(needed) {
			continue
		} // QO8: one nonlocal dependency stops all.
		blocked := pre["probe"] == "planted_secret" && startedPlaceholder(subject["secret"])
		for _, key := range needed {
			blocked = blocked || o.placeholder(key)
		}
		if !blocked {
			calls = append(calls, needed...)
		}
	}
	// QA7/QO8: runbook order comes from the subject, including steps that have
	// no check of their own. Only runbooks with required checks participate.
	for _, bv := range oracleArray(subject["runbooks"]) {
		book := oracleObject(bv)
		steps := oracleArray(book["steps"])
		last := -1
		classOutside := false
		destructive := false
		for _, scope := range c.Input.Scope {
			destructive = destructive || scope == "destructive"
		}
		for _, sv := range steps {
			command := o.command(oracleArray(oracleObject(sv)["words"]))
			classOutside = classOutside || startedPlaceholder(command["class"]) && !destructive
		}
		if classOutside {
			continue
		}
		// QO8: checks beyond the first nonlocal step need a nonlocal call
		// and cannot justify a preceding step that has no check of its own.
		for index, sv := range steps {
			step := oracleObject(sv)
			if !o.local([]any{o.stepKey(book["name"], step)}) {
				break
			}
			for _, id := range ids {
				p := oracleObject(preimages[id])
				if p["probe"] == nil && p["runbook"] == book["name"] && p["step"] == step["name"] {
					last = index
				}
			}
		}
		for index, sv := range steps {
			if index > last {
				break
			}
			step := oracleObject(sv)
			key := o.stepKey(book["name"], step)
			// QO8: a runbook stops at the first nonlocal call; checks in its tail
			// cannot cause preceding local steps to be skipped.
			if !o.local([]any{key}) || o.placeholder(key) {
				break
			}
			calls = append(calls, key)
			run, e := o.run(key)
			if e != nil {
				return nil, e
			}
			held := true
			for _, id := range ids {
				pre := oracleObject(preimages[id])
				if pre["probe"] != nil || pre["runbook"] != book["name"] || pre["step"] != step["name"] {
					continue
				}
				// Section 2: a computation cannot start after reasons 1 and 3–7.
				good, computationCalls, e := o.authored(pre, key, run)
				if e != nil {
					return nil, e
				}
				calls = append(calls, computationCalls...)
				held = held && good
			}
			if !held {
				break
			}
		}
	}
	return offlineCanonicalCallSet(calls)
}

type startedOracle struct {
	subject map[string]any
	runs    map[string]map[string]any
	help    map[string]oracleHelp
}

func startedPlaceholder(v any) bool { return oracleObject(v)["placeholder"] != nil }

func startedKey(words, args []any, env map[string]any, home string, book, step any) map[string]any {
	names := []any{}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range env {
			if !yield(name) {
				return
			}
		}
	}) {
		names = append(names, name)
	}
	return map[string]any{"words": slices.Clone(words), "offline_args": slices.Clone(args), "env": names, "home": home, "runbook": book, "step": step, "computation": nil}
}

func (o startedOracle) command(words []any) map[string]any {
	var best map[string]any
	length := -1
	for _, v := range oracleArray(o.subject["commands"]) {
		command := oracleObject(v)
		prefix := oracleArray(command["words"])
		if len(prefix) > length && len(prefix) <= len(words) && slices.Equal(prefix, words[:len(prefix)]) {
			best, length = command, len(prefix)
		}
	}
	return best
}

func (o startedOracle) placeholder(key any) bool {
	command := o.command(oracleArray(oracleObject(key)["words"]))
	return startedPlaceholder(command["class"]) || startedPlaceholder(command["writes"])
}

func (o startedOracle) local(keys []any) bool {
	for _, v := range keys {
		key := oracleObject(v)
		words := append(slices.Clone(oracleArray(key["words"])), oracleArray(key["offline_args"])...)
		command := o.command(words)
		if command != nil && command["changes_remote"] != false {
			return false
		}
		if oracleUnstatedCall(o.subject, words, o.help) != nil {
			return false
		}
	}
	return true
}

func (o startedOracle) settings(words []any) ([]any, map[string]any, any) {
	args, env := []any{}, map[string]any{}
	var stdin any
	command := o.command(words)
	for _, v := range oracleArray(o.subject["offline"]) {
		setting := oracleObject(v)
		for _, target := range oracleArray(setting["applies_to"]) {
			if slices.Equal(oracleArray(target), oracleArray(command["words"])) {
				args = append(args, oracleArray(setting["args"])...)
				for name, value := range oracleObject(setting["env"]) {
					env[name] = value
				}
				if value, ok := setting["stdin"].(string); ok {
					stdin = fmt.Sprintf("%x", sha256.Sum256([]byte(value)))
				}
			}
		}
	}
	return args, env, stdin
}

func (o startedOracle) stepKey(book any, step map[string]any) map[string]any {
	words := oracleArray(step["words"])
	args, env, stdin := o.settings(words)
	key := startedKey(words, args, env, "runbook", book, step["name"])
	if stdin != nil {
		key["stdin"] = stdin
	}
	return key
}

func (o startedOracle) generated(pre map[string]any) ([]any, error) {
	if pre["words"] == nil && pre["probe"] != "planted_secret" {
		return nil, nil
	} // QP1 empty target.
	args := oracleArray(pre["offline_args"])
	key := startedKey(oracleArray(pre["words"]), args, oracleObject(pre["env"]), "seed", nil, nil)
	_, _, stdin := o.settings(oracleArray(pre["words"]))
	if stdin != nil {
		key["stdin"] = stdin
	}
	switch pre["probe"] {
	case "bare", "byte_bound", "exit_codes", "store_unchanged": // QP2–QP9.
		return []any{key}, nil
	case "unknown_flag", "flag_named", "long_argument": // QP15: ordinary plus own run, even after failed control.
		bad := "--pql-no-such-flag-7b3e"
		if pre["probe"] == "long_argument" {
			bad = strings.Repeat("a", 4096)
		}
		own := oracleObject(copyExpectedOutput(key))
		own["words"] = append(slices.Clone(oracleArray(pre["words"])), bad)
		return []any{key, own}, nil
	case "planted_secret": // QP11: each listed command, even after a leak.
		out := []any{}
		for _, v := range oracleArray(oracleObject(pre["parameters"])["commands"]) {
			command := oracleObject(v)
			k := startedKey(oracleArray(command["words"]), oracleArray(command["offline_args"]), oracleObject(command["env"]), "planted", nil, nil)
			_, _, stdin := o.settings(oracleArray(command["words"]))
			if stdin != nil {
				k["stdin"] = stdin
			}
			out = append(out, k)
		}
		return out, nil
	case "refusal": // QP20: all three calls and all five declared read-backs.
		p := oracleObject(pre["parameters"])
		words, args := oracleArray(pre["words"]), oracleArray(p["args"])
		unconfirmed := append(slices.Clone(words), args...)
		flag := append(append(slices.Clone(words), "--pql-no-such-flag-7b3e"), args...)
		confirm := oracleObject(p["confirm"])
		confirmed := append(slices.Clone(unconfirmed), oracleArray(confirm["args"])...)
		if confirm["position"] == "after_words" {
			confirmed = append(append(slices.Clone(words), oracleArray(confirm["args"])...), args...)
		}
		out := []any{}
		for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
			call := unconfirmed
			switch role {
			case "flag":
				call = flag
			case "confirmed":
				call = confirmed
			case "unconfirmed":
			default:
				if p["read_back"] == nil {
					continue
				}
				read := oracleObject(p["read_back"])
				call = append(slices.Clone(oracleArray(read["words"])), oracleArray(read["args"])...)
			}
			k := startedKey(call, []any{}, nil, "seed", nil, nil)
			hashes := map[string]any{}
			for name, value := range oracleObject(p["env"]) {
				// QE2 parameters already hold the QT5 environment digest.
				hashes[name] = value
			}
			k["refusal"] = map[string]any{"command": words, "role": role, "env": hashes}
			out = append(out, k)
		}
		return out, nil
	default:
		return nil, fmt.Errorf("unsupported generated probe: %v", pre["probe"])
	}
}

func (o startedOracle) run(key map[string]any) (map[string]any, error) {
	// JSON object ordering is stable; the key population is chosen above, never
	// by the recording. A missing observation is an error, not an omitted call.
	run := o.runs[oracleKey(key)]
	if run == nil {
		return nil, fmt.Errorf("started call has no recorded observation: %s", oracleKey(key))
	}
	return run, nil
}

// CompareOfflineStartedCalls applies QT6's exact-set comparison, retaining all
// missing and added keys in the diagnostic. Repeated calls count only once.
func CompareOfflineStartedCalls(expected, actual []any) error {
	want, err := offlineCanonicalCallSet(expected)
	if err != nil {
		return err
	}
	got, err := offlineCanonicalCallSet(actual)
	if err != nil {
		return err
	}
	missing, added := []string{}, []string{}
	wanted, observed := map[string]bool{}, map[string]bool{}
	for _, key := range want {
		wanted[oracleKey(key)] = true
	}
	for _, key := range got {
		observed[oracleKey(key)] = true
	}
	for _, key := range want {
		text := oracleKey(key)
		if !observed[text] {
			missing = append(missing, text)
		}
	}
	for _, key := range got {
		text := oracleKey(key)
		if !wanted[text] {
			added = append(added, text)
		}
	}
	if len(missing) != 0 || len(added) != 0 {
		return fmt.Errorf("missing calls (%d): %s; added calls (%d): %s", len(missing), strings.Join(missing, "; "), len(added), strings.Join(added, "; "))
	}
	return nil
}

func startedForeignBaseline(baseline map[string]any) (bool, error) {
	if lane, ok := baseline["lane"].(string); ok && lane != "offline" {
		return false, nil
	}
	if baseline["baseline_version"] != "2.0" {
		return true, nil
	}
	root := kitpath.Resolve(".", ".")
	current, err := OfflineRulesExpectation(root)
	if err != nil {
		return false, err
	}
	pairs := []map[string]any{current}
	var approved map[string]any
	if err := Read(filepath.Join(root, "docs/specs/approved.json"), &approved); err != nil {
		return false, err
	}
	for _, v := range oracleArray(approved["approved"]) {
		pairs = append(pairs, oracleObject(v))
	}
	rules := oracleObject(copyExpectedOutput(baseline["rules"]))
	// QT6 fills the two baseline digest placeholders from rule files on disk.
	for _, name := range []string{"judge", "conformance"} {
		if rules[name] == "{"+strings.ToUpper(name)+"_RULES}" {
			rules[name] = oracleObject(current[name])["digest"]
		}
	}
	for _, pair := range pairs {
		if rules["judge"] == oracleObject(pair["judge"])["digest"] && rules["conformance"] == oracleObject(pair["conformance"])["digest"] {
			return false, nil
		}
	}
	return true, nil
}
