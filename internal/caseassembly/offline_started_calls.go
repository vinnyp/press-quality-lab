//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"encoding/base64"
	"fmt"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// OfflineDiscoveryCalls derives only the discovery portion of expect.calls.
// It does not supply a complete call expectation: QD4's effect on the other
// subject calls must be settled before that expectation can be completed.
// behaviour is the sealed form's recording, never an engine observation.
// Host faults are deliberately ignored, as QT8 requires for real cases.
func OfflineDiscoveryCalls(c Case, subject, behaviour map[string]any) ([]any, error) {
	calls := []any{}
	// QT6: derivation-only cases start nothing. QS5: an unfilled binary
	// prevents even discovery; a seed/store placeholder does not.
	if c.Kind != "judge-checked" || c.Input.Mode != "offline" || oracleObject(subject["binary"])["placeholder"] != nil {
		return calls, nil
	}
	runs := map[string]map[string]any{}
	for _, value := range oracleArray(behaviour["invocations"]) {
		inv := oracleObject(value)
		key := oracleObject(inv["key"])
		if key["home"] != "empty" {
			continue
		}
		words := oracleArray(key["words"])
		if len(words) == 0 || words[len(words)-1] != "--help" {
			continue
		}
		observations := oracleArray(inv["confined"])
		if len(observations) == 0 {
			return nil, fmt.Errorf("discovery recording has no observation: %v", words)
		}
		runs[oracleKey(words)] = oracleObject(observations[0])
	}
	seen := map[string]bool{}
	stopped := false
	var walk func([]any) error
	walk = func(words []any) error {
		if stopped || seen[oracleKey(words)] {
			return nil
		}
		// QD2: reaching either bound stops the whole walk, including siblings.
		if len(calls) == 4096 || len(words) > 64 {
			stopped = true
			return nil
		}
		seen[oracleKey(words)] = true
		args := append(slices.Clone(words), "--help")
		if words == nil {
			args = []any{"--help"}
		}
		key := map[string]any{"words": args, "offline_args": []any{}, "env": []any{}, "home": "empty", "runbook": nil, "step": nil, "computation": nil}
		calls = append(calls, key)
		run, ok := runs[oracleKey(args)]
		if !ok {
			return fmt.Errorf("discovery recording lacks request: %v", args)
		}
		// QD2/QE8: nonzero exits and cut streams still supply names. Only
		// a request that could not start supplies none.
		if oracleObject(run["end"])["kind"] == "could_not_start" || oracleObject(run["markers"])["could_not_start"] == true {
			return nil
		}
		stream := oracleObject(run["stdout"])
		if fmt.Sprint(stream["bytes"]) == "0" {
			stream = oracleObject(run["stderr"])
		}
		encoded, ok := stream["kept"].(string)
		if !ok {
			return fmt.Errorf("discovery recording lacks kept bytes: %v", args)
		}
		data, err := base64.StdEncoding.DecodeString(encoded)
		if err != nil {
			return fmt.Errorf("discovery kept bytes: %w", err)
		}
		for _, name := range offlineDiscoveryChildren(string(data)) {
			if err := walk(append(slices.Clone(words), name)); err != nil {
				return err
			}
		}
		return nil
	}
	if err := walk([]any{}); err != nil {
		return nil, err
	}
	return offlineCanonicalCallSet(calls)
}

// credit-and-routes section 5 and QD2: one command per line, in listed order;
// aliases are known names for QS15 but are not additional discovery children.
func offlineDiscoveryChildren(text string) []string {
	children := []string{}
	section := false
	for _, line := range strings.Split(text, "\n") {
		if line == "" || line[0] != ' ' {
			section = line == "COMMANDS:" || line == "Commands:" || line == "SUBCOMMANDS:" || strings.HasSuffix(line, " Commands:")
			continue
		}
		if !section {
			continue
		}
		line = strings.TrimLeft(line, " ")
		end := strings.IndexAny(line, " \t")
		name, description := line, ""
		if end >= 0 {
			name, description = line[:end], strings.TrimLeft(line[end:], " \t")
		}
		name = strings.TrimSuffix(name, ",")
		if name == "" || name == "help" || name == "completion" || strings.HasPrefix(description, "(hidden)") || strings.HasPrefix(description, "[hidden]") || strings.HasPrefix(description, "HIDDEN") || slices.Contains(children, name) {
			continue
		}
		children = append(children, name)
	}
	return children
}

// QT6: keys occur once and are sorted by canonical form, independently of the
// walk's execution order. This helper also normalises the observed comparison.
func offlineCanonicalCallSet(calls []any) ([]any, error) {
	byKey := map[string]any{}
	keys := []string{}
	for _, call := range calls {
		data, err := jcs.Canonical(offlineCallJSON(call))
		if err != nil {
			return nil, err
		}
		key := string(data)
		if _, exists := byKey[key]; !exists {
			keys = append(keys, key)
			byKey[key] = call
		}
	}
	slices.Sort(keys)
	out := []any{}
	for _, key := range keys {
		out = append(out, byKey[key])
	}
	return out, nil
}

func offlineCallJSON(value any) any {
	switch v := value.(type) {
	case map[string]any:
		out := strictjson.Object{}
		for key, child := range v {
			out[key] = offlineCallJSON(child)
		}
		return out
	case []any:
		out := strictjson.Array{}
		for _, child := range v {
			out = append(out, offlineCallJSON(child))
		}
		return out
	default:
		return value
	}
}
