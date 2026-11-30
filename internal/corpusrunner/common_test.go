//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/standing"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
)

const kit = "../../" + kitpath.Active

func object(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}
func list(v any) []any {
	a, ok := v.([]any)
	if !ok {
		return nil
	}
	return a
}
func spelling(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

// Input arrays have no order; sorting retains duplicate multiplicities.
func unordered(v any) any {
	switch x := v.(type) {
	case []any:
		a := make([]any, len(x))
		for i, e := range x {
			a[i] = unordered(e)
		}
		slices.SortFunc(a, func(a, b any) int { return strings.Compare(spelling(a), spelling(b)) })
		return a
	case map[string]any:
		m := make(map[string]any, len(x))
		for k, e := range x {
			m[k] = unordered(e)
		}
		return m
	default:
		return v
	}
}

func sameFields(got, want map[string]any, fields []string) error {
	for _, f := range fields {
		a, aok := got[f]
		b, bok := want[f]
		if !aok || !bok || !reflect.DeepEqual(unordered(a), unordered(b)) {
			return fmt.Errorf("field %s differs or is absent", f)
		}
	}
	return nil
}

func compareInput(got, want map[string]any) error {
	fields := []string{"request", "scope", "claimed_tier", "subject_facts", "required", "trials", "markers", "baseline", "retired", "accepted_regressions"}
	if err := sameFields(got, want, fields); err != nil {
		return err
	}
	if len(got) != len(want) {
		return errors.New("input field set differs")
	}
	ga, gok := got["evidence"].([]any)
	wa, wok := want["evidence"].([]any)
	if !gok || !wok || len(ga) != len(wa) {
		return errors.New("evidence count differs or absent")
	}
	index := map[string]map[string]any{}
	for _, v := range ga {
		m := object(v)
		id, ok := m["check_id"].(string)
		if !ok || index[id] != nil {
			return errors.New("missing or repeated check_id")
		}
		index[id] = m
	}
	seen := map[string]bool{}
	for _, v := range wa {
		w := object(v)
		id, ok := w["check_id"].(string)
		if !ok || seen[id] {
			return errors.New("invalid expected check_id")
		}
		seen[id] = true
		g := index[id]
		if g == nil {
			return errors.New("missing evidence")
		}
		if err := sameFields(g, w, []string{"check_id", "outcome", "reason", "failure_kind", "target_size", "precondition_observed", "tier"}); err != nil {
			return err
		}
		gt, gok := g["targets"].([]any)
		wt, wok := w["targets"].([]any)
		if !gok || !wok || len(gt) != len(wt) {
			return errors.New("targets differ or absent")
		}
		// Project only QE19's three target fields, requiring their presence.
		project := func(a []any) ([]any, error) {
			out := make([]any, 0, len(a))
			for _, v := range a {
				m := object(v)
				p := map[string]any{}
				for _, f := range []string{"kind", "id", "tier"} {
					e, ok := m[f]
					if !ok {
						return nil, fmt.Errorf("target field %s absent", f)
					}
					p[f] = e
				}
				out = append(out, p)
			}
			return out, nil
		}
		gp, err := project(gt)
		if err != nil {
			return err
		}
		wp, err := project(wt)
		if err != nil {
			return err
		}
		if !reflect.DeepEqual(unordered(gp), unordered(wp)) {
			return errors.New("target fields differ")
		}
	}
	return nil
}

type trace struct {
	Required []any
	Served   []any
	Homes    []string
}

type result struct {
	Stderr           string
	Stdout           []byte
	RecordBytes      []byte
	Exit             int
	Record           map[string]any
	Baseline         map[string]any
	ComparedBaseline map[string]any
	Rule             string
	MachineHost      map[string]any
	BinaryCommit     string
	ReportExpected   bool
	Trace            trace
}

func compareResult(c caseassembly.Case, want map[string]any, r result) error {
	if c.Expect["machine_facts"] == true {
		raw, err := json.Marshal(c.Expect)
		if err != nil {
			return err
		}
		decoder := json.NewDecoder(bytes.NewReader(raw))
		decoder.UseNumber()
		var expected map[string]any
		if err := decoder.Decode(&expected); err != nil {
			return err
		}
		c.Expect = expected
		if r.MachineHost == nil || r.BinaryCommit == "" {
			return errors.New("machine facts missing")
		}
		c.Expect["host"] = r.MachineHost
		object(c.Expect["report"])["host"] = r.MachineHost
		object(object(c.Expect["report"])["standing"])["binary_commit"] = r.BinaryCommit
		object(c.Expect["standing"])["binary_commit"] = r.BinaryCommit
		entries := object(object(c.Expect["baseline_standing"])["entries"])
		for _, v := range list(object(r.Record["judge_output"])["checks"]) {
			ch := object(v)
			if ch["result"] == "out_of_scope" {
				continue
			}
			entry := object(entries[stringField(ch["id"])])
			if entry != nil {
				for k, v := range r.MachineHost {
					entry[k] = v
				}
			}
		}
	}

	n, ok := c.Expect["exit_code"].(json.Number)
	expected, err := n.Int64()
	if !ok || err != nil || int64(r.Exit) != expected {
		return errors.New("exit code differs")
	}
	if r.ReportExpected {
		lines := strings.Split(strings.TrimSuffix(r.Stderr, "\n"), "\n")
		decoder := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
		decoder.UseNumber()
		var report map[string]any
		if err := decoder.Decode(&report); err != nil {
			return errors.New("report missing or invalid")
		}
		var tail any
		if err := decoder.Decode(&tail); err != io.EOF {
			return errors.New("report missing or invalid")
		}
		if expected, present := c.Expect["report"]; !present || !reflect.DeepEqual(report, expected) {
			return errors.New("report differs")
		}
	}
	if c.Kind == "derivation-only" {
		if r.Record != nil {
			return errors.New("derivation stored a record")
		}
		if r.Rule != c.Expect["rule"] {
			return errors.New("rejection rule differs")
		}
		return nil
	}
	if r.Record == nil {
		return errors.New("stored record missing")
	}
	if r.Record["judge_rejected"] != false {
		return errors.New("judge rejected or missing rejection flag")
	}
	if err := compareInput(object(r.Record["judge_input"]), want); err != nil {
		return err
	}
	output, present := r.Record["judge_output"]
	expectedOutput, expectedPresent := c.Expect["judge_output"]
	if !present || !expectedPresent || !reflect.DeepEqual(output, expectedOutput) {
		return errors.New("judge output differs")
	}
	for _, field := range []string{"host", "standing"} {
		got, ok := r.Record[field]
		expected, present := c.Expect[field]
		if !ok || !present || !reflect.DeepEqual(got, expected) {
			return fmt.Errorf("stored %s differs", field)
		}
	}
	if expected := c.Expect["baseline_standing"]; expected != nil {
		baseline := r.Baseline
		if baseline == nil {
			baseline = r.ComparedBaseline
		}
		if baseline == nil {
			return errors.New("baseline standing missing")
		}
		entries := object(baseline["standings"])
		if baseline["baseline_version"] == "1.0" {
			entries = map[string]any{}
			for _, v := range list(object(baseline["baseline"])["entries"]) {
				entries[stringField(object(v)["check_id"])] = "made_under_1_0"
			}
		}
		overall := "named"
		if len(entries) == 0 {
			overall = "no_entries"
		} else {
			for _, v := range entries {
				if v == "made_under_1_0" {
					overall = "made_under_1_0"
				}
			}
			for _, v := range entries {
				if object(v)["standing"] == "flagged" {
					overall = "flagged"
				}
			}
		}
		e := object(expected)
		raw, err := os.ReadFile(filepath.Join(kit, "named/corpus-list.jsonl"))
		if err != nil {
			return err
		}
		named, err := standing.Parse(raw)
		if err != nil {
			return err
		}
		recorded := map[string]standing.BaselineStanding{}
		for id, v := range entries {
			value := object(v)
			refs := []standing.PromotionRef{}
			for _, p := range list(value["promotions"]) {
				ref := object(p)
				refs = append(refs, standing.PromotionRef{EvidenceSHA256: stringField(ref["evidence_sha256"])})
			}
			status := stringField(value["standing"])
			recorded[id] = standing.BaselineStanding{Standing: status, Promotions: refs}
		}
		withdrawn := named.WithdrawalNote(recorded)
		actualWithdrawn := make([]any, len(withdrawn))
		for i, ref := range withdrawn {
			actualWithdrawn[i] = ref
		}
		if !reflect.DeepEqual(actualWithdrawn, e["withdrawn"]) {
			return errors.New("baseline withdrawal differs")
		}
		if !reflect.DeepEqual(entries, e["entries"]) || overall != e["overall"] {
			return errors.New("baseline standing differs")
		}
	}
	return nil
}

func ratchet(pending bool, failure error) error {
	if pending && failure == nil {
		return errors.New("pending case passed; remove it from pending")
	}
	if !pending && failure != nil {
		return fmt.Errorf("required case failed: %w", failure)
	}
	return nil
}
func pendingSet(data string) map[string]bool {
	m := map[string]bool{}
	for _, line := range strings.Split(data, "\n") {
		line = strings.TrimSpace(line)
		if line != "" && !strings.HasPrefix(line, "#") {
			m[line] = true
		}
	}
	return m
}

func stringField(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
}
