//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"fmt"
	"slices"
	"strings"
)

// CompleteOfflineExpectation completes the differences shared by sealed
// offline cases: judge 1.1 output, QE7 surface marks and 2.0 result metadata.
// It never changes a baseline, evidence, outcomes or the sealed files. The
// subject, preimages and sealed observations supply the independent oracle.
func CompleteOfflineExpectation(c *Case, input, subject, preimages map[string]any, baselines ...map[string]any) error {
	if c.Input.Mode != "offline" {
		return nil
	}
	if output, ok := c.Expect["judge_output"].(map[string]any); ok {
		completed := oracleObject(copyExpectedOutput(output))
		completed["rulebook_version"] = "1.1"
		// Judge N7 keeps replaced out-of-scope entries unchanged. Only an
		// entry made from this output's measured checks gets the new version.
		fresh := map[string]bool{}
		checks := oracleArray(completed["checks"])
		for _, value := range checks {
			check := oracleObject(value)
			switch check["result"] {
			case "held_crediting", "held_non_crediting", "failed_expected":
				id := oracleString(check["id"])
				fresh[id] = true
			}
		}
		anchor := oracleObject(completed["anchor"])
		baseline := oracleObject(anchor["baseline"])
		entries := oracleArray(baseline["entries"])
		for _, value := range entries {
			entry := oracleObject(value)
			id := oracleString(entry["check_id"])
			if fresh[id] {
				entry["rulebook_version"] = "1.1"
			}
		}
		c.Expect["judge_output"] = completed
	}
	required := oracleArray(input["required"])
	for _, value := range required {
		check, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("expected required entry is not an object")
		}
		if check["kind"] != "plain" {
			continue
		}
		id := oracleString(check["id"])
		pre, ok := preimages[id].(map[string]any)
		if !ok {
			return fmt.Errorf("expected preimage missing for %s", id)
		}
		delete(check, "surface")
		if expectedSurface(subject, pre) {
			check["surface"] = true
		}
	}
	return CompleteOfflineFormat(c, subject, preimages, baselines...)
}

func expectedSurface(subject, pre map[string]any) bool {
	if pre["probe"] == "discovery" {
		return true
	}
	// QE7 counts the checked call, never earlier runbook steps, computations,
	// an ordinary bad-input control, or the confirmed refusal control.
	calls := []any{pre["words"]}
	words := oracleArray(pre["words"])
	switch pre["probe"] {
	case "unknown_flag", "flag_named":
		calls = []any{append(slices.Clone(words), "--pql-no-such-flag-7b3e")}
	case "long_argument":
		calls = []any{append(slices.Clone(words), strings.Repeat("a", 4096))}
	}
	parameters := oracleObject(pre["parameters"])
	if pre["probe"] == "planted_secret" {
		calls = nil
		commands := oracleArray(parameters["commands"])
		for _, value := range commands {
			command := oracleObject(value)
			calls = append(calls, command["words"])
		}
	}
	if pre["probe"] == "refusal" {
		words := oracleArray(pre["words"])
		args := oracleArray(parameters["args"])
		calls = []any{append(slices.Clone(words), args...)}
	}
	if len(calls) == 0 {
		return false
	}
	commands := oracleArray(subject["commands"])
	for _, value := range calls {
		words, ok := value.([]any)
		if !ok {
			return false
		}
		longest := -1
		bareDeclared := false
		for _, value := range commands {
			command := oracleObject(value)
			prefix, ok := command["words"].([]any)
			if !ok {
				continue
			}
			bareDeclared = bareDeclared || len(prefix) == 0
			if len(prefix) <= len(words) && slices.Equal(prefix, words[:len(prefix)]) && len(prefix) > longest {
				longest = len(prefix)
			}
		}
		if slices.Contains(words, any("--help")) || slices.Contains(words, any("-h")) || len(words) > 0 && words[0] == "help" {
			continue
		}
		if longest >= 0 && len(words) > longest && words[longest] == "help" {
			continue
		}
		if longest <= 0 && !bareDeclared {
			continue
		}
		return false
	}
	return true
}

// Copying keeps input baselines intact even when a caller shares objects.
func copyExpectedOutput(value any) any {
	switch value := value.(type) {
	case map[string]any:
		out := map[string]any{}
		for key, child := range value {
			out[key] = copyExpectedOutput(child)
		}
		return out
	case []any:
		out := make([]any, len(value))
		for i, child := range value {
			out[i] = copyExpectedOutput(child)
		}
		return out
	default:
		return value
	}
}
