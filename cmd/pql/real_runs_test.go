//go:build real_runs && scripted

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type realDifference struct {
	Case      string                     `json:"case"`
	Key       observe.Key                `json:"key"`
	Field     string                     `json:"field"`
	Expected  map[string]json.RawMessage `json:"expected"`
	Mechanism string                     `json:"mechanism"`
	Reason    string                     `json:"reason"`
}

type realTotals struct {
	Cases   int `json:"cases"`
	Calls   int `json:"calls"`
	Keys    int `json:"distinct_keys"`
	NotMade int `json:"listed_keys_not_made"`
}
type realExpectations struct {
	Totals      realTotals       `json:"totals"`
	Differences []realDifference `json:"differences"`
}
type realRunReport struct {
	realTotals
	Differences int
}

func realJSON(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err)
	}
	return string(b)
}

func realCases(kit string) ([]caseassembly.Case, error) {
	b, err := os.ReadFile(filepath.Join(kit, "KIT.sha256"))
	if err != nil {
		return nil, err
	}
	var cases []caseassembly.Case
	seen := map[string]bool{}
	for _, line := range strings.Split(string(b), "\n") {
		fields := strings.Fields(line)
		if len(fields) != 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if !strings.HasPrefix(name, "cases/") || !strings.HasSuffix(name, "/case.json") {
			continue
		}
		if seen[name] {
			return nil, fmt.Errorf("duplicate case %s", name)
		}
		seen[name] = true
		var c caseassembly.Case
		if err := caseassembly.Read(filepath.Join(kit, name), &c); err != nil {
			return nil, fmt.Errorf("missing case %s: %w", name, err)
		}
		if c.Input.Mode == "offline" && c.Input.Verifier == "scripted" {
			cases = append(cases, c)
		}
	}
	if len(cases) == 0 {
		return nil, fmt.Errorf("no offline scripted cases")
	}
	calls := 0
	for _, c := range cases {
		calls += len(c.Invocations)
	}
	if calls == 0 {
		return nil, fmt.Errorf("no calls in offline scripted cases")
	}
	return cases, nil
}

func realExpected(path string, cases []caseassembly.Case) (realExpectations, error) {
	var doc realExpectations
	if err := caseassembly.Read(path, &doc); err != nil {
		return doc, err
	}
	known := map[string]bool{}
	for _, c := range cases {
		known[c.ID] = true
	}
	rows := doc.Differences
	seen := map[string]bool{}
	for _, row := range rows {
		id := row.Case + realJSON(row.Key) + row.Field
		if !known[row.Case] {
			return doc, fmt.Errorf("unknown expected difference case %s", row.Case)
		}
		if seen[id] || row.Reason == "" || !slices.Contains([]string{"confinement", "system", "program-change"}, row.Mechanism) || len(row.Expected) == 0 {
			return doc, fmt.Errorf("invalid expected difference %s", id)
		}
		seen[id] = true
		if _, ok := row.Expected[runtime.GOOS]; !ok {
			if _, ok = row.Expected["all"]; !ok {
				return doc, fmt.Errorf("missing expected value for %s: %s", runtime.GOOS, id)
			}
		}
	}
	return doc, nil
}

func realValue(v map[string]any, field string) any {
	var value any = v
	for _, part := range strings.Split(field, ".") {
		m, ok := value.(map[string]any)
		if !ok {
			return nil
		}
		value = m[part]
	}
	return value
}

// Compare only program facts. The sandbox alone owns markers.confinement,
// decoys and planted.control_end; the engine supplies home_changes.control_detected.
var realFields = []string{"end", "stdout.bytes", "stdout.sha256", "stdout.cut", "stderr.bytes", "stderr.sha256", "stderr.cut", "home_changes.changes", "planted.atime_moved", "planted.same_file", "leak_scan.leaks", "leak_scan.bound_reached", "printed_value", "markers.could_not_start"}

func realSet(v any) []string {
	out := []string{}
	if a, ok := v.([]any); ok {
		for _, x := range a {
			out = append(out, realJSON(x))
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

func realCompare(caseID string, key observe.Key, want, got map[string]any, expected []realDifference, seen map[int]bool) []string {
	var failures []string
	for _, field := range realFields {
		a, b := realValue(want, field), realValue(got, field)
		if field == "home_changes.changes" || field == "leak_scan.leaks" {
			a, b = realSet(a), realSet(b)
		}
		equal := realJSON(a) == realJSON(b)
		matched := false
		for i, row := range expected {
			if row.Case != caseID || realJSON(row.Key) != realJSON(key) || row.Field != field {
				continue
			}
			matched = true
			if equal {
				failures = append(failures, fmt.Sprintf("%s call %s field %s expected difference did not occur in this call", caseID, realJSON(key), field))
				continue
			}
			value, ok := row.Expected[runtime.GOOS]
			if !ok {
				value = row.Expected["all"]
			}
			var exact any
			d := json.NewDecoder(bytes.NewReader(value))
			d.UseNumber()
			if err := d.Decode(&exact); err != nil {
				failures = append(failures, fmt.Sprintf("%s call %s field %s invalid expected value: %v", caseID, realJSON(key), field, err))
				continue
			}
			if field == "home_changes.changes" || field == "leak_scan.leaks" {
				exact = realSet(exact)
			}
			if realJSON(exact) != realJSON(b) {
				failures = append(failures, fmt.Sprintf("%s call %s field %s got %s expected difference %s (recording %s)", caseID, realJSON(key), field, realJSON(b), realJSON(exact), realJSON(a)))
			} else {
				seen[i] = true
			}
		}
		if !matched && !equal {
			failures = append(failures, fmt.Sprintf("%s call %s field %s real %s recording %s", caseID, realJSON(key), field, realJSON(b), realJSON(a)))
		}
	}
	return failures
}

func realFinish(caseID string, wanted map[string]int, scripted, actual []string, expected []realDifference, seen map[int]bool) []string {
	var failures []string
	for _, calls := range [][]string{scripted, actual} {
		for _, key := range calls {
			if wanted[key] == 0 {
				failures = append(failures, fmt.Sprintf("%s call %s field calls expected 0 (extra call) outside invocations", caseID, key))
			}
		}
	}
	for i := 0; i < max(len(scripted), len(actual)); i++ {
		a, b := "<end>", "<end>"
		if i < len(scripted) {
			a = scripted[i]
		}
		if i < len(actual) {
			b = actual[i]
		}
		if a != b {
			failures = append(failures, fmt.Sprintf("%s call sequence differs at call %d: scripted %s real %s", caseID, i+1, a, b))
			break
		}
	}
	for i, row := range expected {
		if row.Case == caseID && !seen[i] {
			failures = append(failures, fmt.Sprintf("%s call %s field %s expected difference did not occur", caseID, realJSON(row.Key), row.Field))
		}
	}
	slices.Sort(failures)
	return failures
}

func realCheckTotals(got, want realTotals) error {
	if got != want {
		return fmt.Errorf("real-run totals differ: got %+v expected %+v", got, want)
	}
	return nil
}

type realTrialSource struct {
	caseID        string
	recorded      observe.Source
	real          *offlineSource
	recordings    map[string]map[string]any
	wanted, calls map[string]int
	sequence      []string
	mutation      string
	expected      []realDifference
	seen          map[int]bool
	problems      []string
}

func (s *realTrialSource) Controls() (observe.Controls, error) { return s.recorded.Controls() }
func (s *realTrialSource) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	// A Spec.Control run belongs to the sandbox, so it is never run for real.
	if spec.Control {
		return s.recorded.Observe(key, spec)
	}
	id := realJSON(key)
	s.calls[id]++
	s.sequence = append(s.sequence, id)
	if s.real == nil {
		return s.recorded.Observe(key, spec)
	}
	// Controls inject at the source boundary, leaving the case's invocation list intact.
	if s.mutation == "extra_call" && len(s.sequence) == 1 {
		if _, err := s.Observe(key, spec); err != nil {
			return observe.Run{}, err
		}
	}
	run, err := s.real.Observe(key, spec)
	if err != nil {
		return run, fmt.Errorf("%s call %s real observation: %w", s.caseID, id, err)
	}
	if len(s.sequence) == 1 {
		switch s.mutation {
		case "copy_changed":
			run = observe.Run{CopyChanged: true}
		case "output_cut_after_exit":
			run.OutputCutAfterExit = true
		case "home_unreadable":
			run.Details.Home.Unreadable = true
		case "home_incomplete":
			run.Details.Home.Incomplete = true
		case "leak_unreadable":
			run.Details.LeakScan.Unreadable = true
		}
	}
	if problem := realNotEvaluated(run); problem != "" {
		s.problems = append(s.problems, fmt.Sprintf("%s call %s not evaluated: %s", s.caseID, id, problem))
		return s.recorded.Observe(key, spec)
	}
	// Mask the same encoded forms, in the same order, as MaskParityBytes.
	// That helper is necessity_test-only; this trial must compile without that tag.
	if spec.Canary != "" {
		run.Stdout = realMask(run.Stdout, spec.Canary)
		run.Stderr = realMask(run.Stderr, spec.Canary)
		for i, change := range run.Details.Home.Changes {
			if change.Kind != "file" || change.Change == "removed" {
				continue
			}
			data, err := os.ReadFile(filepath.Join(spec.HomePath, change.Path))
			if err != nil {
				return run, err
			}
			digest := fmt.Sprintf("%x", sha256.Sum256(data))
			if change.Digest == nil || *change.Digest != digest {
				return run, fmt.Errorf("%s call %s changed file digest differs: %s", s.caseID, id, change.Path)
			}
			masked := fmt.Sprintf("%x", sha256.Sum256(realMask(data, spec.Canary)))
			run.Details.Home.Changes[i].Digest = &masked
		}
	}
	run.Details.Stdout = offlineStream(run.Stdout, run.StdoutCut)
	run.Details.Stderr = offlineStream(run.Stderr, run.StderrCut)
	got := observe.ProjectRun(run)
	// Attribution beyond whether the budget ended the program is sandbox data.
	// Keep the termination kind, code or signal NAME and the budget fact only.
	end := realEnd(got["end"])
	end["budget"] = run.End.EngineKilled && run.End.BudgetExpired && run.End.RunningAtBudget
	got["end"] = end
	if strings.HasPrefix(s.mutation, "field_") && len(s.sequence) == 1 {
		field := strings.TrimPrefix(s.mutation, "field_")
		parts := strings.Split(field, ".")
		m := got
		for _, part := range parts[:len(parts)-1] {
			if m[part] == nil {
				m[part] = map[string]any{}
			}
			m = realAs[map[string]any](m[part])
		}
		var changed any = "changed"
		if field == "home_changes.changes" || field == "leak_scan.leaks" {
			changed = []any{"changed"}
		}
		m[parts[len(parts)-1]] = changed
	}
	if s.mutation == "missing_recording" && len(s.sequence) == 1 {
		delete(s.recordings, id)
	}
	want, ok := s.recordings[id]
	if !ok {
		s.problems = append(s.problems, fmt.Sprintf("%s call %s field recording real present recording absent", s.caseID, id))
	} else {
		if s.mutation == "partial_difference" && s.calls[id] == 1 {
			for _, row := range s.expected {
				if row.Case == s.caseID && realJSON(row.Key) == id {
					got["printed_value"] = "deliberate difference"
				}
			}
		}
		s.problems = append(s.problems, realCompare(s.caseID, key, want, got, s.expected, s.seen)...)
	}
	return s.recorded.Observe(key, spec)
}

func realNotEvaluated(run observe.Run) string {
	switch {
	case run.CopyChanged:
		return "private copy changed"
	case run.OutputCutAfterExit:
		return "output cut after exit"
	case run.Details.Home.Unreadable:
		return "home unreadable"
	case run.Details.Home.Incomplete:
		return "home incomplete"
	case run.Details.LeakScan.Unreadable:
		return "leak scan unreadable"
	default:
		return ""
	}
}

func realProblems(t *testing.T, problems []string) {
	t.Helper()
	if problems == nil {
		problems = []string{}
	}
	slices.Sort(problems)
	fmt.Printf("REAL_RUN_PROBLEMS %s\n", realJSON(problems))
	for _, problem := range problems {
		t.Error(problem)
	}
}

func realMask(data []byte, canary string) []byte {
	from, to := observe.EncodeForms(canary), observe.EncodeForms("pqlcanary00000000000000000000000000000000")
	for i, form := range from {
		data = bytes.ReplaceAll(data, []byte(form.Text), []byte(to[i].Text))
	}
	return data
}

func realAs[T any](value any) T {
	result, ok := value.(T)
	if !ok {
		panic(fmt.Sprintf("real-run fixture: unexpected %T", value))
	}
	return result
}

func realEnd(value any) map[string]any {
	end := realAs[map[string]any](value)
	out := map[string]any{"kind": end["kind"], "budget": end["by"] == "budget"}
	if end["kind"] == "exit" {
		out["code"] = end["code"]
	} else {
		out["signal"] = end["signal"]
	}
	return out
}

func realRecordings(t *testing.T, kit, form string) map[string]map[string]any {
	t.Helper()
	var doc struct {
		Invocations []struct {
			Key        observe.Key
			Unconfined map[string]any
			Confined   []map[string]any
		}
	}
	if err := caseassembly.Read(filepath.Join(kit, "behaviour", form+".json"), &doc); err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, inv := range doc.Invocations {
		r := inv.Unconfined
		if r == nil {
			r = inv.Confined[0]
		}
		r["end"] = realEnd(r["end"])
		out[realJSON(inv.Key)] = r
	}
	return out
}

func realCasePass(t *testing.T, kit string, c caseassembly.Case, binary string, s *realTrialSource, actual bool) {
	t.Helper()
	l := caseassembly.Assemble(t, kit, filepath.Join(kit, "cases", c.ID), c)
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	mode := os.FileMode(0700)
	if c.Input.Form == "not-executable" {
		mode = 0600
	}
	target := filepath.Join(l.Subject, "bin/subject")
	if err := os.WriteFile(target, data, mode); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(target, mode); err != nil {
		t.Fatal(err)
	}
	script := filepath.Join(l.Subject, "computations/overruns.sh")
	if _, err := os.Stat(script); err == nil {
		b, e := os.ReadFile("../../testdata/offline-subject/computations/overruns.sh")
		if e != nil {
			t.Fatal(e)
		}
		if e = os.WriteFile(script, b, 0700); e != nil {
			t.Fatal(e)
		}
	} else if !os.IsNotExist(err) {
		t.Fatal(err)
	}
	host := filepath.Join(l.Work, "host.json")
	if err := os.WriteFile(host, []byte(realJSON(c.Input.Host)), 0600); err != nil {
		t.Fatal(err)
	}
	options := commandOptions{Verifier: "scripted", Host: host, Behaviour: filepath.Join(kit, "behaviour", c.Input.Form+".json")}
	d := collectionDependencies(options)
	d.IDs = func() (int, int) { return 1000, 1000 }
	d.Workspace = func() (*throwaway.Workspace, error) { return throwaway.BeginAt(l.Work) }
	d.ReadStoreRoot = func() (string, error) { return filepath.Join(l.Config, "absent"), nil }
	d.StoreRoot = func() (string, error) { return l.Config, nil }
	d.Write = func(store.Record) error { return nil }
	original := d.Source
	d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
		recorded, close, err := original(p, w)
		if err != nil {
			return nil, close, err
		}
		s.recorded = recorded
		if !actual {
			return s, close, nil
		}
		s.real, err = newOfflineSource(p, w)
		if err != nil {
			return nil, close, err
		}
		controls, err := s.real.Controls()
		if err != nil {
			return nil, close, err
		}
		if !controls.KnownFastWithin || !controls.ReadCalibrationMoved || !controls.PrivateCopyUnchanged {
			return nil, close, fmt.Errorf("not evaluated: real controls %+v", controls)
		}
		return s, close, nil
	}
	previous := collectionDependencies
	collectionDependencies = func(commandOptions) grade.Dependencies { return d }
	defer func() { collectionDependencies = previous }()
	args := []string{c.Input.Request, filepath.Join(l.Subject, c.Input.SubjectFile), "--verifier", "scripted", "--host", host, "--behaviour", options.Behaviour, "--scope", strings.Join(c.Input.Scope, ",")}
	if l.Baseline != "" {
		args = append(args, "--baseline", l.Baseline)
	}
	var diagnostic bytes.Buffer
	// Use the command path as the corpus runner does: mode and usage guards
	// run before grade.Run, including the offline steering refusal.
	if code := run(args, strings.NewReader(""), io.Discard, &diagnostic); code == 70 {
		s.problems = append(s.problems, fmt.Sprintf("%s engine fault: %s", c.ID, diagnostic.String()))
	}
}

func realCase(t *testing.T, kit string, c caseassembly.Case, binary string, expected []realDifference) realRunReport {
	t.Helper()
	s := &realTrialSource{caseID: c.ID, recordings: realRecordings(t, kit, c.Input.Form), wanted: map[string]int{}, calls: map[string]int{}, expected: expected, seen: map[int]bool{}, mutation: os.Getenv("PQL_REAL_RUN_MUTATION")}
	for _, key := range c.Invocations {
		s.wanted[realJSON(key)]++
	}
	realCasePass(t, kit, c, binary, s, false)
	scripted := slices.Clone(s.sequence)
	s.sequence = nil
	s.calls = map[string]int{}
	realCasePass(t, kit, c, binary, s, true)
	s.problems = append(s.problems, realFinish(c.ID, s.wanted, scripted, s.sequence, expected, s.seen)...)
	realProblems(t, s.problems)
	notMade := 0
	for key := range s.wanted {
		if s.calls[key] == 0 {
			notMade++
		}
	}
	return realRunReport{realTotals: realTotals{Cases: 1, Calls: len(s.sequence), Keys: len(s.calls), NotMade: notMade}, Differences: len(s.seen)}
}

func TestRealRuns(t *testing.T) {
	start := time.Now()
	kit, err := filepath.Abs("../../" + kitpath.Offline)
	if err != nil {
		t.Fatal(err)
	}
	if override := os.Getenv("PQL_REAL_RUN_KIT"); override != "" {
		kit = override
	}
	cases, err := realCases(kit)
	if err != nil {
		realProblems(t, []string{err.Error()})
		return
	}
	expectedPath := "../../testdata/real-runs/expected-differences.json"
	if override := os.Getenv("PQL_REAL_RUN_EXPECTED"); override != "" {
		expectedPath = override
	}
	expected, err := realExpected(expectedPath, cases)
	if err != nil {
		realProblems(t, []string{err.Error()})
		return
	}
	if child := os.Getenv("PQL_REAL_RUN_CASE"); child != "" {
		for _, c := range cases {
			if c.ID == child {
				report := realCase(t, kit, c, os.Getenv("PQL_REAL_RUN_BINARY"), expected.Differences)
				fmt.Printf("REAL_RUN_RESULT %s\n", realJSON(report))
				return
			}
		}
		t.Fatalf("missing child case %s", child)
	}
	// Build everything before any case process starts. Each child prepares only
	// its own case, avoiding Linux ETXTBSY from concurrent fork and file writes.
	forms := map[string]string{}
	for _, c := range cases {
		if forms[c.Input.Form] == "" {
			forms[c.Input.Form] = formtest.BuildOffline(t, c.Input.Form)
		}
	}
	// Fail closed before starting the first case, even if all cases reject early.
	calibration, _, _ := offlineTestSource(t, "exit 0", "")
	controls, err := calibration.Controls()
	if err != nil || !controls.KnownFastWithin || !controls.ReadCalibrationMoved {
		t.Fatalf("not evaluated: real controls %+v: %v", controls, err)
	}
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	limit := make(chan struct{}, runtime.NumCPU())
	var timing sync.RWMutex
	var totals sync.Mutex
	report := realRunReport{}
	t.Run("cases", func(t *testing.T) {
		for _, c := range cases {
			t.Run(strings.ReplaceAll(c.ID, "-", "_"), func(t *testing.T) {
				t.Parallel()
				limit <- struct{}{}
				defer func() { <-limit }()
				// Budget-ending cases run alone, with no build or other case competing for
				// CPU or disk. Other cases use at most one child per processor.
				timed := false
				recordings := realRecordings(t, kit, c.Input.Form)
				for _, key := range c.Invocations {
					r := recordings[realJSON(key)]
					if realValue(r, "end.budget") == true {
						timed = true
					}
				}
				if timed {
					timing.Lock()
					defer timing.Unlock()
				} else {
					timing.RLock()
					defer timing.RUnlock()
				}
				command := exec.Command(executable, "-test.run=^TestRealRuns$", "-test.timeout=5m")
				command.Env = slices.DeleteFunc(os.Environ(), func(s string) bool {
					return strings.HasPrefix(s, "PQL_REAL_RUN_CASE=") || strings.HasPrefix(s, "PQL_REAL_RUN_BINARY=") || strings.HasPrefix(s, "PQL_SCRIPTED_TRACE=")
				})
				command.Env = append(command.Env, "PQL_REAL_RUN_CASE="+c.ID, "PQL_REAL_RUN_BINARY="+forms[c.Input.Form], "PQL_SCRIPTED_TRACE=")
				output, err := command.CombinedOutput()
				if err != nil {
					t.Errorf("%s child: %v\n%s", c.ID, err, output)
				}
				count := 0
				for _, line := range strings.Split(string(output), "\n") {
					if strings.HasPrefix(line, "REAL_RUN_RESULT ") {
						count++
						var r realRunReport
						if err := json.Unmarshal([]byte(strings.TrimPrefix(line, "REAL_RUN_RESULT ")), &r); err != nil {
							t.Error(err)
							continue
						}
						totals.Lock()
						report.Cases += r.Cases
						report.Calls += r.Calls
						report.Keys += r.Keys
						report.NotMade += r.NotMade
						report.Differences += r.Differences
						totals.Unlock()
					}
				}
				if count != 1 {
					t.Errorf("%s child reported %d results, expected 1", c.ID, count)
				}
			})
		}
	})
	if os.Getenv("PQL_REAL_RUN_MUTATION") == "wrong_difference_total" {
		report.Differences++
	}
	var problems []string
	if report.Differences != len(expected.Differences) {
		problems = append(problems, fmt.Sprintf("real-run differences differ: got %d expected %d", report.Differences, len(expected.Differences)))
	}
	if err := realCheckTotals(report.realTotals, expected.Totals); err != nil {
		problems = append(problems, err.Error())
	}
	realProblems(t, problems)
	fmt.Printf("real-runs: %d cases, %d calls (%d distinct keys), %d expected differences, %d listed keys not made, elapsed %s\n", report.Cases, report.Calls, report.Keys, report.Differences, report.NotMade, time.Since(start))
}

func TestRealRunsControls(t *testing.T) {
	kit, err := filepath.Abs("../../" + kitpath.Offline)
	if err != nil {
		t.Fatal(err)
	}
	cases, err := realCases(kit)
	if err != nil {
		t.Fatal(err)
	}
	var fixture caseassembly.Case
	for _, c := range cases {
		if c.ID == "case-001" {
			fixture = c
		}
	}
	if fixture.ID == "" || len(fixture.Invocations) < 2 {
		t.Fatal("missing positive control case")
	}
	binary := formtest.BuildOffline(t, fixture.Input.Form)
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	mutations := []string{"positive", "missing_case", "missing_call", "stdout_digest", "no_cases", "unused_difference", "wrong_difference", "extra_call", "wrong_total", "partial_difference", "copy_changed", "output_cut_after_exit", "home_unreadable", "home_incomplete", "leak_unreadable", "missing_recording", "unknown_case", "duplicate_row", "empty_reason", "unknown_mechanism", "missing_system", "wrong_difference_total"}
	for _, field := range []string{"end", "stdout.bytes", "stdout.sha256", "stdout.cut", "stderr.bytes", "stderr.sha256", "stderr.cut", "home_changes.changes", "planted.atime_moved", "planted.same_file", "leak_scan.leaks", "leak_scan.bound_reached", "printed_value", "markers.could_not_start"} {
		mutations = append(mutations, "field_"+field)
	}
	for _, mutation := range mutations {
		t.Run(strings.ReplaceAll(mutation, ".", "_"), func(t *testing.T) {
			root := t.TempDir()
			write := func(path string, b []byte) {
				t.Helper()
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, b, 0600); err != nil {
					t.Fatal(err)
				}
			}
			caseName := filepath.Join("cases", fixture.ID, "case.json")
			c := fixture
			if mutation == "missing_call" {
				c.Invocations = slices.Clone(c.Invocations[1:])
			}
			write(filepath.Join(root, caseName), []byte(realJSON(c)))
			subjectBytes, err := os.ReadFile(filepath.Join(kit, "cases", fixture.ID, c.Input.SubjectFile))
			if err != nil {
				t.Fatal(err)
			}
			write(filepath.Join(root, "cases", fixture.ID, c.Input.SubjectFile), subjectBytes)
			if err := os.CopyFS(filepath.Join(root, "subjects", c.Input.Form), os.DirFS(filepath.Join(kit, "subjects", c.Input.Form))); err != nil {
				t.Fatal(err)
			}
			var recording map[string]any
			if err := caseassembly.Read(filepath.Join(kit, "behaviour", c.Input.Form+".json"), &recording); err != nil {
				t.Fatal(err)
			}
			entries := realAs[[]any](recording["invocations"])
			entry := realAs[map[string]any](entries[0])
			key := realAs[map[string]any](entry["key"])
			if mutation == "stdout_digest" || mutation == "wrong_difference" {
				for _, entry := range entries {
					inv := realAs[map[string]any](entry)
					if realJSON(inv["key"]) != realJSON(fixture.Invocations[0]) {
						continue
					}
					key = realAs[map[string]any](inv["key"])
					for _, r := range realAs[[]any](inv["confined"]) {
						stream := realAs[map[string]any](realAs[map[string]any](r)["stdout"])
						digest := realAs[string](stream["sha256"])
						replacement := "0"
						if digest[0] == '0' {
							replacement = "1"
						}
						stream["sha256"] = replacement + digest[1:]
					}
				}
			}
			write(filepath.Join(root, "behaviour", c.Input.Form+".json"), []byte(realJSON(recording)))
			manifest := "digest  " + filepath.ToSlash(caseName) + "\n"
			if mutation == "no_cases" {
				manifest = ""
			}
			write(filepath.Join(root, "KIT.sha256"), []byte(manifest))
			if mutation == "missing_case" {
				if err := os.Remove(filepath.Join(root, caseName)); err != nil {
					t.Fatal(err)
				}
			}
			expected := []realDifference{}
			if slices.Contains([]string{"unused_difference", "wrong_difference", "partial_difference", "unknown_case", "duplicate_row", "empty_reason", "unknown_mechanism", "missing_system"}, mutation) {
				field := "end"
				value := json.RawMessage(`{"kind":"exit","code":99,"budget":false}`)
				if mutation == "wrong_difference" {
					field = "stdout.sha256"
					value = json.RawMessage(`"another-value"`)
				}
				if mutation == "partial_difference" {
					keyBytes := []byte(realJSON(fixture.Invocations[0]))
					if err := json.Unmarshal(keyBytes, &key); err != nil {
						t.Fatal(err)
					}
					field = "printed_value"
					value = json.RawMessage(`"deliberate difference"`)
				}
				expected = append(expected, realDifference{Case: c.ID, Key: key, Field: field, Expected: map[string]json.RawMessage{"all": value}, Mechanism: "system", Reason: "Deliberate control mutation."})
			}
			if len(expected) > 0 {
				switch mutation {
				case "unknown_case":
					expected[0].Case = "case-unknown"
				case "duplicate_row":
					expected = append(expected, expected[0])
				case "empty_reason":
					expected[0].Reason = ""
				case "unknown_mechanism":
					expected[0].Mechanism = "unknown"
				case "missing_system":
					expected[0].Expected = map[string]json.RawMessage{"other": json.RawMessage(`null`)}
				}
			}
			expectation := filepath.Join(root, "expected.json")
			doc := realExpectations{Totals: realTotals{Cases: 1, Calls: 43, Keys: 30}, Differences: expected}
			if mutation == "wrong_total" {
				doc.Totals.Cases = 2
			}
			write(expectation, []byte(realJSON(doc)))
			command := exec.Command(executable, "-test.run=^TestRealRuns$", "-test.timeout=2m")
			command.Env = slices.DeleteFunc(os.Environ(), func(s string) bool {
				return strings.HasPrefix(s, "PQL_REAL_RUN_") || strings.HasPrefix(s, "PQL_SCRIPTED_TRACE=")
			})
			command.Env = append(command.Env, "PQL_REAL_RUN_KIT="+root, "PQL_REAL_RUN_EXPECTED="+expectation, "PQL_REAL_RUN_CASE="+c.ID, "PQL_REAL_RUN_BINARY="+binary, "PQL_SCRIPTED_TRACE=")
			command.Env = append(command.Env, "PQL_REAL_RUN_MUTATION="+mutation)
			if mutation == "wrong_total" || mutation == "wrong_difference_total" {
				command.Env = slices.DeleteFunc(command.Env, func(s string) bool { return strings.HasPrefix(s, "PQL_REAL_RUN_CASE=") })
			}
			output, err := command.CombinedOutput()
			wantProblems := []string{}
			seedCall := "case-001 call " + realJSON(fixture.Invocations[0])
			helpKey := observe.Key{"words": []string{"--help"}, "offline_args": []string{}, "env": []string{}, "home": "empty", "computation": nil, "runbook": nil, "step": nil}
			helpCall := "case-001 call " + realJSON(helpKey)
			repeat := func(problem string, count int) {
				for range count {
					wantProblems = append(wantProblems, problem)
				}
			}
			const digest = "3fe2148c968a19a20732c911a2e1acd154157ac7fe1c6a1fa998a3af77e42876"
			const changedDigest = "0fe2148c968a19a20732c911a2e1acd154157ac7fe1c6a1fa998a3af77e42876"
			switch mutation {
			case "positive":
			case "missing_case":
				wantProblems = append(wantProblems, "missing case cases/case-001/case.json: open "+filepath.Join(root, caseName)+": no such file or directory")
			case "missing_call":
				repeat(seedCall+" field calls expected 0 (extra call) outside invocations", 10)
			case "stdout_digest":
				repeat(seedCall+" field stdout.sha256 real "+realJSON(digest)+" recording "+realJSON(changedDigest), 5)
			case "no_cases":
				wantProblems = append(wantProblems, "no offline scripted cases")
			case "unused_difference":
				wantProblems = append(wantProblems, seedCall+" field end expected difference did not occur")
				repeat(seedCall+" field end expected difference did not occur in this call", 5)
			case "wrong_difference":
				wantProblems = append(wantProblems, seedCall+" field stdout.sha256 expected difference did not occur")
				repeat(seedCall+" field stdout.sha256 got "+realJSON(digest)+" expected difference \"another-value\" (recording "+realJSON(changedDigest)+")", 5)
			case "extra_call":
				next := observe.Key{"words": []string{"account", "--help"}, "offline_args": []string{}, "env": []string{}, "home": "empty", "computation": nil, "runbook": nil, "step": nil}
				wantProblems = append(wantProblems, "case-001 call sequence differs at call 2: scripted "+realJSON(next)+" real "+realJSON(helpKey))
			case "wrong_total":
				wantProblems = append(wantProblems, "real-run totals differ: got {Cases:1 Calls:43 Keys:30 NotMade:0} expected {Cases:2 Calls:43 Keys:30 NotMade:0}")
			case "wrong_difference_total":
				wantProblems = append(wantProblems, "real-run differences differ: got 1 expected 0")
			case "partial_difference":
				repeat(seedCall+" field printed_value expected difference did not occur in this call", 4)
			case "copy_changed", "output_cut_after_exit", "home_unreadable", "home_incomplete", "leak_unreadable":
				reason := map[string]string{"copy_changed": "private copy changed", "output_cut_after_exit": "output cut after exit", "home_unreadable": "home unreadable", "home_incomplete": "home incomplete", "leak_unreadable": "leak scan unreadable"}[mutation]
				wantProblems = append(wantProblems, helpCall+" not evaluated: "+reason)
			case "missing_recording":
				wantProblems = append(wantProblems, helpCall+" field recording real present recording absent")
			case "unknown_case":
				wantProblems = append(wantProblems, "unknown expected difference case case-unknown")
			case "duplicate_row", "empty_reason", "unknown_mechanism":
				wantProblems = append(wantProblems, "invalid expected difference case-001"+realJSON(fixture.Invocations[0])+"end")
			case "missing_system":
				wantProblems = append(wantProblems, "missing expected value for "+runtime.GOOS+": case-001"+realJSON(fixture.Invocations[0])+"end")
			default:
				field := strings.TrimPrefix(mutation, "field_")
				// These are the independent facts of the known-good help call.
				values := map[string]string{
					"end":          `{"budget":false,"code":0,"kind":"exit"}`,
					"stdout.bytes": "306", "stdout.sha256": `"3fe2148c968a19a20732c911a2e1acd154157ac7fe1c6a1fa998a3af77e42876"`, "stdout.cut": "false",
					"stderr.bytes": "0", "stderr.sha256": `"e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855"`, "stderr.cut": "false",
					"home_changes.changes": "[]", "planted.atime_moved": "null", "planted.same_file": "null",
					"leak_scan.leaks": "[]", "leak_scan.bound_reached": "false", "printed_value": "null", "markers.could_not_start": "false",
				}
				changed := `"changed"`
				if field == "home_changes.changes" || field == "leak_scan.leaks" {
					changed = `["\"changed\""]`
				}
				wantProblems = append(wantProblems, helpCall+" field "+field+" real "+changed+" recording "+values[field])
			}
			slices.Sort(wantProblems)
			var gotProblems []string
			problemLines, resultLines := 0, 0
			var result realRunReport
			for _, line := range strings.Split(string(output), "\n") {
				if encoded, ok := strings.CutPrefix(line, "REAL_RUN_PROBLEMS "); ok {
					problemLines++
					if e := json.Unmarshal([]byte(encoded), &gotProblems); e != nil {
						t.Fatal(e)
					}
				}
				if encoded, ok := strings.CutPrefix(line, "REAL_RUN_RESULT "); ok {
					resultLines++
					if e := json.Unmarshal([]byte(encoded), &result); e != nil {
						t.Fatal(e)
					}
				}
			}
			if problemLines != 1 || len(gotProblems) != len(wantProblems) || !slices.Equal(gotProblems, wantProblems) || (err == nil) != (mutation == "positive") {
				t.Fatalf("mutation %s: error %v, problem lines %d\ngot %s\nwant %s\n%s", mutation, err, problemLines, realJSON(gotProblems), realJSON(wantProblems), output)
			}
			if mutation == "positive" && (resultLines != 1 || result != (realRunReport{realTotals: realTotals{Cases: 1, Calls: 43, Keys: 30}, Differences: 0})) {
				t.Fatalf("positive totals: %d result lines, %+v", resultLines, result)
			}
		})
	}
}
