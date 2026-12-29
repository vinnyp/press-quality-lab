//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"fmt"
	"path/filepath"
	"reflect"
	"slices"
	"strconv"
	"strings"
)

// OfflineOracle supplies the same reviewed expectations to narrower tests of a
// whole sealed case. The corpus separately requires the original to fail and
// checks the complete difference, including causes and the report. Assemble
// receives the original case, before this comparison-only completion.
func OfflineOracle(root, source string, c Case) (Case, map[string]any, error) {
	if c.Input.Mode != "offline" {
		return c, nil, nil
	}
	c.Expect = copyExpectedOutput(c.Expect).(map[string]any)
	var input, subject, preimages map[string]any
	if c.Kind == "judge-checked" {
		for name, target := range map[string]*map[string]any{"input.json": &input, "preimages.json": &preimages, c.Input.SubjectFile: &subject} {
			if err := Read(filepath.Join(source, name), target); err != nil {
				return c, nil, err
			}
		}
	}
	if subject == nil {
		_ = Read(filepath.Join(source, c.Input.SubjectFile), &subject)
	}
	var baseline map[string]any
	if c.Input.Baseline != nil {
		_ = Read(filepath.Join(source, *c.Input.Baseline), &baseline)
	}
	if err := CompleteOfflineExpectation(&c, input, subject, preimages, baseline); err != nil {
		return c, nil, err
	}
	listing, err := ReadOfflineDifferences(root)
	if err != nil {
		return c, nil, err
	}
	return ApplyOfflineOracle(c, input, listing)
}

// ApplyOfflineOracle verifies every old member before applying a reviewed edit.
func ApplyOfflineOracle(c Case, input map[string]any, listing OfflineDifferenceList) (Case, map[string]any, error) {
	if c.Input.Mode != "offline" {
		return c, input, nil
	}
	c.Expect = copyExpectedOutput(c.Expect).(map[string]any)
	expected, _ := OfflineComparisonDocuments(c, input, OfflineObservation{})
	for _, entry := range listing.Cases {
		if entry.ID != c.ID {
			continue
		}
		for _, change := range entry.Differences {
			parts := strings.Split(strings.TrimPrefix(change.Member, "/"), "/")
			for i, part := range parts {
				parts[i] = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
			}
			if err := applyOracleMember(expected, parts, change); err != nil {
				return c, nil, fmt.Errorf("%s %s: %w", c.ID, change.Member, err)
			}
		}
	}
	// The case and baseline input remain private copies of the sealed oracle.
	expect := map[string]any{}
	for k, v := range c.Expect {
		expect[k] = v
	}
	c.Expect = expect
	for _, field := range []string{"exit_code", "rule", "judge_output", "host", "standing", "report"} {
		if v := expected[field]; v != nil {
			c.Expect[field] = v
		} else {
			delete(c.Expect, field)
		}
	}
	if expected["record_present"] == true {
		c.Kind = "judge-checked"
	} else {
		c.Kind = "derivation-only"
	}
	c.Invocations = append(append([]any{}, c.Invocations...), oracleArray(expected["additional_invocations"])...)
	causes := oracleObject(expected["causes"])
	if len(causes) > 0 {
		ids := []string{}
		for id := range causes {
			ids = append(ids, id)
		}
		slices.Sort(ids)
		rows := []any{}
		for _, id := range ids {
			rows = append(rows, map[string]any{"check_id": id, "cause": causes[id]})
		}
		c.Expect["causes"] = rows
	}
	completed := oracleObject(expected["judge_input"])
	if completed == nil {
		return c, nil, nil
	}
	// Baselines are inputs, and their versions and ordering are never completed.
	for k, v := range input {
		if k != "required" && k != "evidence" {
			completed[k] = v
		}
	}
	evidence := oracleObject(completed["evidence"])
	for _, value := range oracleArray(input["evidence"]) {
		old := oracleObject(value)
		id, _ := old["check_id"].(string)
		current := oracleObject(evidence[id])
		if current != nil && reflect.DeepEqual(unorderedOracle(old["targets"]), current["targets"]) {
			current["targets"] = old["targets"]
		}
	}
	ids := []string{}
	for id := range evidence {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	rows := []any{}
	for _, id := range ids {
		rows = append(rows, evidence[id])
	}
	completed["evidence"] = rows
	return c, completed, nil
}

func applyOracleMember(root any, parts []string, change OfflineDifference) error {
	if len(parts) == 0 {
		return fmt.Errorf("empty member")
	}
	key := parts[0]
	switch parent := root.(type) {
	case map[string]any:
		old, present := parent[key]
		if len(parts) > 1 {
			if !present {
				return fmt.Errorf("old parent absent")
			}
			return applyOracleMember(old, parts[1:], change)
		}
		if present != change.OldPresent || present && !reflect.DeepEqual(old, change.Old) {
			return fmt.Errorf("old value differs")
		}
		if change.NewPresent {
			parent[key] = copyExpectedOutput(change.New)
		} else {
			delete(parent, key)
		}
	case []any:
		index, err := strconv.Atoi(key)
		if err != nil || index < 0 || index >= len(parent) {
			return fmt.Errorf("invalid array member")
		}
		if len(parts) > 1 {
			return applyOracleMember(parent[index], parts[1:], change)
		}
		if !change.OldPresent || !change.NewPresent || !reflect.DeepEqual(parent[index], change.Old) {
			return fmt.Errorf("old array value differs")
		}
		parent[index] = copyExpectedOutput(change.New)
	default:
		return fmt.Errorf("old parent is not a container")
	}
	return nil
}
