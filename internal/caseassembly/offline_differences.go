//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"strings"
)

type OfflineDifference struct {
	Member     string   `json:"member"`
	Old        any      `json:"old"`
	New        any      `json:"new"`
	OldPresent bool     `json:"old_present"`
	NewPresent bool     `json:"new_present"`
	Rules      []string `json:"rules"`
}

// OfflineObservation is the part of a corpus run that its sealed oracle checks.
type OfflineObservation struct {
	Served   []any
	Exit     int
	Rule     string
	Record   map[string]any
	Baseline map[string]any
	Report   any
}

var offlineGeneratedCauses = strings.Fields("ordinary_run_failed rejection_is_success flag_check_not_held stream_cut change_not_detectable home_not_inspected read_back_missing read_back_unusable refusal_not_shown flag_control_inconclusive confirmation_not_shown rows_cut rows_unreadable zero_rows listing_incomplete no_credit_left remote_effect_unstated real_home_changed")

func oracleObject(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}
func oracleArray(v any) []any {
	a, ok := v.([]any)
	if !ok {
		return nil
	}
	return a
}

// OfflineComparisonDocuments projects exactly the fields the corpus compares.
// Input arrays are unordered; output and report arrays keep their order.
func OfflineComparisonDocuments(c Case, input map[string]any, r OfflineObservation) (map[string]any, map[string]any) {
	expected := map[string]any{"exit_code": c.Expect["exit_code"], "rule": c.Expect["rule"], "report": c.Expect["report"], "record_present": c.Kind == "judge-checked"}
	actual := map[string]any{"exit_code": json.Number(fmt.Sprint(r.Exit)), "rule": nil, "report": r.Report, "record_present": r.Record != nil}
	if r.Rule != "" {
		actual["rule"] = r.Rule
	}
	expected["judge_rejected"] = nil
	if c.Kind == "judge-checked" {
		expected["judge_rejected"] = false
	}
	actual["judge_rejected"] = r.Record["judge_rejected"]
	expected["additional_invocations"] = []any{}
	allowed := map[string]bool{}
	for _, key := range c.Invocations {
		raw := oracleJSON(key)
		allowed[string(raw)] = true
	}
	extras := []any{}
	seen := map[string]bool{}
	for _, key := range r.Served {
		raw := oracleJSON(key)
		spelling := string(raw)
		if !allowed[spelling] && !seen[spelling] {
			extras = append(extras, key)
			seen[spelling] = true
		}
	}
	slices.SortFunc(extras, func(a, b any) int {
		aa := oracleJSON(a)
		bb := oracleJSON(b)
		return strings.Compare(string(aa), string(bb))
	})
	actual["additional_invocations"] = extras
	expectedCauses := map[string]any{}
	for _, value := range oracleArray(c.Expect["causes"]) {
		v := oracleObject(value)
		expectedCauses[fmt.Sprint(v["check_id"])] = v["cause"]
	}
	actualCauses := map[string]any{}
	for _, value := range oracleArray(r.Record["next_actions"]) {
		v := oracleObject(value)
		id := fmt.Sprint(v["check_id"])
		cause := oracleString(v["cause"])
		_, named := expectedCauses[id]
		if named || slices.Contains(offlineGeneratedCauses, cause) {
			actualCauses[id] = v["cause"]
		}
	}
	expected["causes"], actual["causes"] = expectedCauses, actualCauses
	for _, field := range []string{"judge_input", "judge_output", "host", "standing"} {
		expected[field] = nil
		actual[field] = r.Record[field]
		if c.Kind == "judge-checked" {
			if field == "judge_input" {
				expected[field] = input
			} else {
				expected[field] = c.Expect[field]
			}
		}
	}
	expected["judge_input"] = projectOfflineInput(oracleObject(expected["judge_input"]))
	actual["judge_input"] = projectOfflineInput(oracleObject(actual["judge_input"]))
	if c.Input.Request == "anchor" && c.Expect["baseline_standing"] != nil {
		expected["baseline_standing"] = oracleObject(c.Expect["baseline_standing"])["entries"]
		actual["baseline_standing"] = r.Baseline["standings"]
	}
	// Universal format members are checked for every offline result, including
	// cases with no semantic difference in the temporary inventory.
	if offline := oracleObject(c.Expect["offline_format"]); offline != nil {
		expected["record_format"], actual["record_format"] = nil, nil
		if c.Expect["offline_collected"] == true {
			format := map[string]any{"record_version": "2.0", "spec_version": "2.0", "rules": c.Expect["rules"]}
			for _, field := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
				format[field] = offline[field]
			}
			expected["record_format"] = format
		}
		if r.Record != nil {
			actual["record_format"] = offlineFormatProjection(r.Record, []string{"record_version", "spec_version", "rules", "statements", "left_out", "unstated", "unstated_calls", "standing"})
		}
		expected["baseline_format"], actual["baseline_format"] = nil, nil
		if c.Input.Request == "anchor" && oracleObject(oracleObject(c.Expect["judge_output"])["anchor"])["result"] == "anchored" {
			rules := oracleObject(c.Expect["rules"])
			expected["baseline_format"] = map[string]any{"baseline_version": "2.0", "spec_version": "2.0", "rules": map[string]any{"judge": oracleObject(rules["judge"])["digest"], "conformance": oracleObject(rules["conformance"])["digest"], "approved": rules["approved"]}}
		}
		if r.Baseline != nil {
			actual["baseline_format"] = offlineFormatProjection(r.Baseline, []string{"baseline_version", "spec_version", "rules", "standings"})
		}
	}
	return expected, actual
}

func offlineFormatProjection(doc map[string]any, fields []string) map[string]any {
	out := map[string]any{}
	for _, field := range fields {
		if value, present := doc[field]; present {
			out[field] = value
		}
	}
	return out
}

func projectOfflineInput(input map[string]any) any {
	if input == nil {
		return nil
	}
	out := map[string]any{}
	for k, v := range input {
		out[k] = unorderedOracle(v)
	}
	evidence := map[string]any{}
	for _, value := range oracleArray(input["evidence"]) {
		v := oracleObject(value)
		e := map[string]any{}
		for _, k := range []string{"check_id", "outcome", "reason", "failure_kind", "target_size", "precondition_observed", "tier"} {
			if x, ok := v[k]; ok {
				e[k] = x
			}
		}
		targets := []any{}
		for _, value := range oracleArray(v["targets"]) {
			target := oracleObject(value)
			p := map[string]any{}
			for _, k := range []string{"kind", "id", "tier"} {
				if x, ok := target[k]; ok {
					p[k] = x
				}
			}
			targets = append(targets, p)
		}
		if raw, ok := v["targets"]; ok {
			if _, valid := raw.([]any); valid {
				e["targets"] = unorderedOracle(targets)
			} else {
				e["targets"] = raw
			}
		}
		id := fmt.Sprint(v["check_id"])
		// Duplicate evidence is retained, so it cannot match the checked inventory.
		if prior, exists := evidence[id]; exists {
			evidence[id] = []any{prior, e}
		} else {
			evidence[id] = e
		}
	}
	if raw, ok := input["evidence"]; ok {
		if _, valid := raw.([]any); valid {
			out["evidence"] = evidence
		} else {
			out["evidence"] = raw
		}
	}
	return out
}

func unorderedOracle(v any) any {
	switch v := v.(type) {
	case []any:
		out := make([]any, len(v))
		for i, e := range v {
			out[i] = unorderedOracle(e)
		}
		slices.SortFunc(out, func(a, b any) int {
			aa := oracleJSON(a)
			bb := oracleJSON(b)
			return strings.Compare(string(aa), string(bb))
		})
		return out
	case map[string]any:
		out := map[string]any{}
		for k, e := range v {
			out[k] = unorderedOracle(e)
		}
		return out
	default:
		return v
	}
}

// OfflineDocumentDifferences emits a deterministic exact member diff.
func OfflineDocumentDifferences(expected, actual map[string]any) []OfflineDifference {
	out := []OfflineDifference{}
	var walk func(string, any, any, bool, bool)
	walk = func(path string, a, b any, ap, bp bool) {
		if ap == bp && reflect.DeepEqual(a, b) {
			return
		}
		am, aok := a.(map[string]any)
		bm, bok := b.(map[string]any)
		if ap && bp && aok && bok {
			keys := []string{}
			for k := range am {
				keys = append(keys, k)
			}
			for k := range bm {
				if _, ok := am[k]; !ok {
					keys = append(keys, k)
				}
			}
			slices.Sort(keys)
			for _, k := range keys {
				av, ap := am[k]
				bv, bp := bm[k]
				escaped := strings.ReplaceAll(strings.ReplaceAll(k, "~", "~0"), "/", "~1")
				walk(path+"/"+escaped, av, bv, ap, bp)
			}
			return
		}
		aa, aok := a.([]any)
		ba, bok := b.([]any)
		if ap && bp && aok && bok && len(aa) == len(ba) {
			for i := range aa {
				walk(fmt.Sprintf("%s/%d", path, i), aa[i], ba[i], true, true)
			}
			return
		}
		out = append(out, OfflineDifference{Member: path, Old: a, New: b, OldPresent: ap, NewPresent: bp})
	}
	walk("", expected, actual, true, true)
	slices.SortFunc(out, func(a, b OfflineDifference) int { return strings.Compare(a.Member, b.Member) })
	return out
}

// oracleString reads an optional string; absent or differently typed values
// retain the empty fallback used by these historical corpus projections.
func oracleString(value any) string {
	text, ok := value.(string)
	if !ok {
		return ""
	}
	return text
}

// oracleJSON encodes JSON fixture values. A value outside the JSON domain is
// a corpus defect and must stop comparison rather than compare empty bytes.
func oracleJSON(value any) []byte {
	data, err := json.Marshal(value)
	if err != nil {
		panic(fmt.Sprintf("encode corpus JSON: %v", err))
	}
	return data
}
