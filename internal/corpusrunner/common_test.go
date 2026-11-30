//go:build scripted || (darwin && macos_evidence)

package corpusrunner

import (
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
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
	Stderr      string
	Stdout      []byte
	RecordBytes []byte
	Exit        int
	Record      map[string]any
	Baseline    map[string]any
	Rule        string
	Trace       trace
}

func compareResult(c caseassembly.Case, want map[string]any, r result) error {
	n, ok := c.Expect["exit_code"].(json.Number)
	expected, err := n.Int64()
	if !ok || err != nil || int64(r.Exit) != expected {
		return errors.New("exit code differs")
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
