//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// OfflineDifferenceFile is the sole temporary inventory removed by U13.
const OfflineDifferenceFile = "testdata/offline-legacy-differences.json"

type OfflineDifference struct {
	Member     string   `json:"member"`
	Old        any      `json:"old"`
	New        any      `json:"new"`
	OldPresent bool     `json:"old_present"`
	NewPresent bool     `json:"new_present"`
	Rules      []string `json:"rules"`
}

type OfflineDifferenceEntry struct {
	ID          string              `json:"id"`
	Explanation string              `json:"explanation"`
	Differences []OfflineDifference `json:"differences"`
}

type OfflineDifferenceList struct {
	Cases []OfflineDifferenceEntry `json:"cases"`
}

// ReadOfflineDifferences validates the entire inventory, even on a sharded run.
func ReadOfflineDifferences(root string) (OfflineDifferenceList, error) {
	var listing OfflineDifferenceList
	if err := Read(filepath.Join(root, OfflineDifferenceFile), &listing); err != nil {
		return listing, err
	}
	changes, err := os.ReadFile(filepath.Join(root, kitpath.Current, "CHANGES.md"))
	if err != nil {
		return listing, err
	}
	cases := map[string]Case{}
	for _, entry := range listing.Cases {
		var c Case
		if err := Read(filepath.Join(root, kitpath.Offline, "cases", entry.ID, "case.json"), &c); err != nil {
			return listing, err
		}
		cases[entry.ID] = c
	}
	return listing, ValidateOfflineDifferences(listing, cases, string(changes))
}

// ValidateOfflineDifferences accepts rules from one CHANGES row per member.
func ValidateOfflineDifferences(list OfflineDifferenceList, cases map[string]Case, changes string) error {
	type clauseRange struct {
		family      string
		first, last int
	}
	type clauseRow struct {
		ids    map[string]bool
		ranges []clauseRange
	}
	rows := []clauseRow{}
	rangePattern := regexp.MustCompile(`(Q[A-Z])([0-9]+) to (Q[A-Z])([0-9]+)`)
	pattern := regexp.MustCompile(`Q[A-Z][0-9]+`)
	for _, line := range strings.Split(changes, "\n") {
		if !strings.HasPrefix(line, "| ") {
			continue
		}
		cells := strings.Split(line, "|")
		ids := map[string]bool{}
		for _, id := range pattern.FindAllString(cells[1], -1) {
			ids[id] = true
		}
		row := clauseRow{ids: ids}
		for _, bounds := range rangePattern.FindAllStringSubmatch(cells[1], -1) {
			first, errFirst := strconv.Atoi(bounds[2])
			last, errLast := strconv.Atoi(bounds[4])
			if bounds[1] == bounds[3] && errFirst == nil && errLast == nil {
				row.ranges = append(row.ranges, clauseRange{bounds[1], first, last})
			}
		}
		rows = append(rows, row)
	}
	seen := map[string]bool{}
	for _, entry := range list.Cases {
		c, ok := cases[entry.ID]
		if !ok || c.ID != entry.ID {
			return fmt.Errorf("offline difference case does not exist: %s", entry.ID)
		}
		if seen[entry.ID] {
			return fmt.Errorf("duplicate offline difference case: %s", entry.ID)
		}
		seen[entry.ID] = true
		if c.Input.Mode != "offline" || slices.Contains(c.Input.Scope, "steering") {
			return fmt.Errorf("non-offline case listed: %s", entry.ID)
		}
		if strings.TrimSpace(entry.Explanation) == "" || len(entry.Differences) == 0 {
			return fmt.Errorf("offline difference lacks explanation or changes: %s", entry.ID)
		}
		members := map[string]bool{}
		for _, d := range entry.Differences {
			if d.Member == "" || !strings.HasPrefix(d.Member, "/") || members[d.Member] {
				return fmt.Errorf("invalid or repeated changed member: %s %s", entry.ID, d.Member)
			}
			members[d.Member] = true
			if d.OldPresent == d.NewPresent && reflect.DeepEqual(d.Old, d.New) {
				return fmt.Errorf("unchanged member listed: %s %s", entry.ID, d.Member)
			}
			matched := false
			for _, row := range rows {
				all := len(d.Rules) > 0
				for _, rule := range d.Rules {
					contains := row.ids[rule]
					if !contains && len(rule) > 2 {
						number, err := strconv.Atoi(rule[2:])
						if err == nil && strconv.Itoa(number) == rule[2:] {
							for _, bounds := range row.ranges {
								contains = contains || rule[:2] == bounds.family && bounds.first <= number && number <= bounds.last
							}
						}
					}
					all = all && contains
				}
				matched = matched || all
			}
			if !matched {
				return fmt.Errorf("offline difference has no single explaining rule row: %s %s", entry.ID, d.Member)
			}
		}
	}
	return nil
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

func oracleObject(v any) map[string]any { m, _ := v.(map[string]any); return m }
func oracleArray(v any) []any           { a, _ := v.([]any); return a }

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
		raw, _ := json.Marshal(key)
		allowed[string(raw)] = true
	}
	extras := []any{}
	seen := map[string]bool{}
	for _, key := range r.Served {
		raw, _ := json.Marshal(key)
		spelling := string(raw)
		if !allowed[spelling] && !seen[spelling] {
			extras = append(extras, key)
			seen[spelling] = true
		}
	}
	slices.SortFunc(extras, func(a, b any) int {
		aa, _ := json.Marshal(a)
		bb, _ := json.Marshal(b)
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
		cause, _ := v["cause"].(string)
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
			aa, _ := json.Marshal(a)
			bb, _ := json.Marshal(b)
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

// CheckOfflineDifferences requires precisely the listed changes. A stale entry,
// an unlisted failure, or any extra change fails; this is not a pending-case skip.
func CheckOfflineDifferences(list OfflineDifferenceList, id string, differences []OfflineDifference) error {
	var wanted []OfflineDifference
	for _, entry := range list.Cases {
		if entry.ID == id {
			wanted = entry.Differences
			break
		}
	}
	if len(wanted) > 0 && len(differences) == 0 {
		return fmt.Errorf("listed offline case passed: %s", id)
	}
	for i := range differences {
		differences[i].Rules = nil
	}
	normalized := make([]OfflineDifference, len(wanted))
	copy(normalized, wanted)
	for i := range normalized {
		normalized[i].Rules = nil
	}
	if len(differences) == 0 && len(wanted) == 0 {
		return nil
	}
	if !reflect.DeepEqual(differences, normalized) {
		return fmt.Errorf("offline differences do not match inventory: %s", id)
	}
	return nil
}
