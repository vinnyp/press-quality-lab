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
		completed := copyExpectedOutput(output).(map[string]any)
		completed["rulebook_version"] = "1.1"
		// Judge N7 keeps replaced out-of-scope entries unchanged. Only an
		// entry made from this output's measured checks gets the new version.
		fresh := map[string]bool{}
		checks, _ := completed["checks"].([]any)
		for _, value := range checks {
			check, _ := value.(map[string]any)
			switch check["result"] {
			case "held_crediting", "held_non_crediting", "failed_expected":
				id, _ := check["id"].(string)
				fresh[id] = true
			}
		}
		anchor, _ := completed["anchor"].(map[string]any)
		baseline, _ := anchor["baseline"].(map[string]any)
		entries, _ := baseline["entries"].([]any)
		for _, value := range entries {
			entry, _ := value.(map[string]any)
			id, _ := entry["check_id"].(string)
			if fresh[id] {
				entry["rulebook_version"] = "1.1"
			}
		}
		c.Expect["judge_output"] = completed
	}
	required, _ := input["required"].([]any)
	for _, value := range required {
		check, ok := value.(map[string]any)
		if !ok {
			return fmt.Errorf("expected required entry is not an object")
		}
		if check["kind"] != "plain" {
			continue
		}
		id, _ := check["id"].(string)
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
	words, _ := pre["words"].([]any)
	switch pre["probe"] {
	case "unknown_flag", "flag_named":
		calls = []any{append(slices.Clone(words), "--pql-no-such-flag-7b3e")}
	case "long_argument":
		calls = []any{append(slices.Clone(words), strings.Repeat("a", 4096))}
	}
	parameters, _ := pre["parameters"].(map[string]any)
	if pre["probe"] == "planted_secret" {
		calls = nil
		commands, _ := parameters["commands"].([]any)
		for _, value := range commands {
			command, _ := value.(map[string]any)
			calls = append(calls, command["words"])
		}
	}
	if pre["probe"] == "refusal" {
		words, _ := pre["words"].([]any)
		args, _ := parameters["args"].([]any)
		calls = []any{append(slices.Clone(words), args...)}
	}
	if len(calls) == 0 {
		return false
	}
	commands, _ := subject["commands"].([]any)
	for _, value := range calls {
		words, ok := value.([]any)
		if !ok {
			return false
		}
		longest := -1
		bareDeclared := false
		for _, value := range commands {
			command, _ := value.(map[string]any)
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
