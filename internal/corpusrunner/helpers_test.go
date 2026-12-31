//go:build scripted

package corpusrunner

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"sort"
	"strings"
	"testing"
)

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

// A pending live case names its unresolved question on the next line.
func documentedPending(data, id string) bool {
	lines := strings.Split(data, "\n")
	found := false
	for i, line := range lines {
		if strings.TrimSpace(line) != id {
			continue
		}
		found = true
		if i+1 >= len(lines) {
			return false
		}
		reason := strings.TrimSpace(lines[i+1])
		if !strings.HasPrefix(reason, "#") || strings.TrimSpace(strings.TrimPrefix(reason, "#")) == "" {
			return false
		}
	}
	return found
}

func list(v any) []any {
	a, ok := v.([]any)
	if !ok {
		return nil
	}
	return a
}

func object(v any) map[string]any {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}
	return m
}

const offlineKit = "../../" + kitpath.Certified

func ratchet(pending bool, failure error) error {
	if pending && failure == nil {
		return errors.New("pending case passed; remove it from pending")
	}
	if !pending && failure != nil {
		return fmt.Errorf("required case failed: %w", failure)
	}
	return nil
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

func spelling(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func stringField(v any) string {
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return s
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

func assertError(t *testing.T, err error, want string) {
	t.Helper()
	got := ""
	if err != nil {
		got = err.Error()
	}
	if got != want {
		t.Fatalf("error %q, want %q", got, want)
	}
}

func clone(t *testing.T, m map[string]any) map[string]any {
	t.Helper()
	path := filepath.Join(t.TempDir(), "fixture.json")
	b, err := json.Marshal(m)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, b, 0600); err != nil {
		t.Fatal(err)
	}
	var out map[string]any
	read(t, path, &out)
	return out
}

func fixture(t *testing.T, id string) (caseassembly.Case, map[string]any, map[string]any, map[string]any) {
	t.Helper()
	return fixtureAt(t, offlineKit, id)
}

func fixtureAt(t *testing.T, kit, id string) (caseassembly.Case, map[string]any, map[string]any, map[string]any) {
	t.Helper()
	source := filepath.Join(kit, "cases", id)
	var c caseassembly.Case
	var input, subject, pre map[string]any
	read(t, filepath.Join(source, "case.json"), &c)
	read(t, filepath.Join(source, c.Input.SubjectFile), &subject)
	if c.Kind == "judge-checked" {
		read(t, filepath.Join(source, "input.json"), &input)
		read(t, filepath.Join(source, "preimages.json"), &pre)
	}
	if filepath.Clean(kit) == filepath.Clean(offlineKit) {
		var baseline map[string]any
		if c.Input.Baseline != nil {
			if err := caseassembly.Read(filepath.Join(source, *c.Input.Baseline), &baseline); err != nil {
				t.Fatal(err)
			}
		}
		if err := caseassembly.CompleteOfflineExpectation(&c, input, subject, pre, baseline); err != nil {
			t.Fatal(err)
		}
	}
	return c, input, subject, pre
}

func read(t *testing.T, path string, v any) {
	t.Helper()
	if err := caseassembly.Read(path, v); err != nil {
		t.Fatal(err)
	}
}

// resultRules computes QR19 independently from the rule files, and QR4 from
// the tested executable's build information. Case digests are placeholders.
func resultRules(t testing.TB, engine string) map[string]any {
	t.Helper()
	info, err := buildinfo.ReadFile(engine)
	if err != nil {
		t.Fatal(err)
	}
	commit, modified := "unknown", ""
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			commit = setting.Value
		}
		if setting.Key == "vcs.modified" {
			modified = setting.Value
		}
	}
	if modified != "false" || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(commit) {
		commit = "unknown"
	}
	result := map[string]any{"approved": nil, "reason": "no_match", "commit": commit}
	if commit == "unknown" {
		result["reason"] = "unknown_commit"
	}
	for _, spec := range []struct{ name, version string }{{"judge", "1.1"}, {"conformance", "2.0"}, {"steering", "1.3"}} {
		base := filepath.Join("../../docs/specs", spec.name)
		names, err := filepath.Glob(filepath.Join(base, "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		schemas, err := filepath.Glob(filepath.Join(base, "schema", "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, schemas...)
		sort.Strings(names)
		rows := []any{}
		for _, path := range names {
			if filepath.Base(path) == "CHANGES.md" || filepath.Base(path) == "CASES.md" {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(base, path)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, []any{filepath.ToSlash(relative), "file", fmt.Sprintf("%x", sha256.Sum256(raw))})
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		result[spec.name] = map[string]any{"version": spec.version, "digest": fmt.Sprintf("%x", sha256.Sum256(raw))}
	}
	var approved struct {
		Approved []map[string]any `json:"approved"`
	}
	raw, err := os.ReadFile("../../docs/specs/approved.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &approved); err != nil {
		t.Fatal(err)
	}
	if commit != "unknown" {
		for _, entry := range approved.Approved {
			matches := true
			for _, name := range []string{"judge", "conformance", "steering"} {
				matches = matches && object(entry[name])["digest"] == object(result[name])["digest"]
			}
			if matches {
				result["approved"], result["reason"] = entry["name"], nil
			}
		}
	}
	return result
}

// substituteResultRules replaces only build-dependent identity placeholders.
func substituteResultRules(report, rules map[string]any) {
	if object(report["rules"]) != nil {
		report["rules"] = rules
	}
}

func corpusExportDirectory(active bool) string {
	if active {
		return os.Getenv("PQL_CORPUS_COPIES")
	}
	return ""
}

func exportCopies(directory, id string, record, baseline map[string]any) error {
	if directory == "" {
		return nil
	}
	if !filepath.IsAbs(directory) {
		return errors.New("copy directory must be absolute")
	}
	// Baselines are validated when the real path stores one. Scripted grades store records only.
	for suffix, document := range map[string]map[string]any{".record.json": record, ".baseline.json": baseline} {
		if document == nil && suffix == ".baseline.json" {
			continue
		}
		if document == nil {
			return fmt.Errorf("missing export %s", suffix)
		}
		data, err := json.Marshal(document)
		if err != nil {
			return err
		}
		if err := os.WriteFile(filepath.Join(directory, id+suffix), data, 0600); err != nil {
			return err
		}
	}
	return nil
}
