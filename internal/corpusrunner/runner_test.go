//go:build scripted

// Package corpusrunner tests collection independently of production decoders.
package corpusrunner

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
)

// Trace is the append-only JSON stream shared with the scripted source in PR6.
// The first event is {"kind":"required","value":[]}; subsequent events append
// one served key or one home. Even a rejection writes the empty required event.
// The trace path lives outside the per-run workspace.
func readTrace(path string) (trace, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return trace{}, err
	}
	tr := trace{Served: []any{}, Homes: []string{}}
	decoder := json.NewDecoder(bytes.NewReader(data))
	decoder.UseNumber()
	for {
		var event map[string]any
		err := decoder.Decode(&event)
		if err == io.EOF {
			break
		}
		if err != nil {
			return tr, err
		}
		if len(event) != 2 {
			return tr, errors.New("trace event fields differ")
		}
		if tr.Required == nil && event["kind"] != "required" {
			return tr, errors.New("trace required event missing")
		}
		switch event["kind"] {
		case "required":
			required, ok := event["value"].([]any)
			if !ok || tr.Required != nil {
				return tr, errors.New("invalid or repeated required event")
			}
			tr.Required = required
		case "served":
			if object(event["value"]) == nil {
				return tr, errors.New("trace served key missing")
			}
			tr.Served = append(tr.Served, event["value"])
		case "home":
			home, ok := event["value"].(string)
			if !ok || home == "" {
				return tr, errors.New("trace home missing")
			}
			tr.Homes = append(tr.Homes, home)
		default:
			return tr, errors.New("unknown trace event")
		}
	}
	if tr.Required == nil {
		return tr, errors.New("trace required event missing")
	}
	return tr, nil
}

func placeholder(v any) bool { o := object(v); _, ok := o["placeholder"]; return len(o) == 1 && ok }
func discovery(k map[string]any) bool {
	words := list(k["words"])
	if k["home"] != "empty" || k["computation"] != nil || len(words) == 0 {
		return false
	}
	return words[len(words)-1] == "--help"
}

// levelTwoPlaceholder independently follows QS5's dependency bullets. Command
// selection uses the longest declared prefix, including the bare binary.
func levelTwoPlaceholder(subject, pre map[string]any, scopes ...any) bool {
	if placeholder(subject["binary"]) {
		return true
	}
	probe := pre["probe"]
	if probe == "discovery" {
		return placeholder(subject["declared_count"])
	}
	if placeholder(subject["seed"]) || placeholder(subject["store"]) {
		return true
	}
	blockedCommand := func(words []any) bool {
		longest := -1
		blocked := false
		for _, value := range list(subject["commands"]) {
			command := object(value)
			prefix := list(command["words"])
			if len(prefix) <= len(words) && len(prefix) > longest && (len(prefix) == 0 || reflect.DeepEqual(prefix, words[:len(prefix)])) {
				longest = len(prefix)
				blocked = placeholder(command["class"]) || placeholder(command["writes"])
			}
		}
		return blocked
	}
	// E-54: resolve every source class independently of check words.
	destructive := false
	for _, scope := range scopes {
		destructive = destructive || scope == "destructive"
	}
	if pre["runbook"] != nil && !destructive {
		for _, v := range list(subject["runbooks"]) {
			b := object(v)
			if b["name"] != pre["runbook"] {
				continue
			}
			for _, st := range list(b["steps"]) {
				words := list(object(st)["words"])
				best := -1
				var selected map[string]any
				for _, cv := range list(subject["commands"]) {
					c := object(cv)
					prefix := list(c["words"])
					if len(prefix) > best && len(prefix) <= len(words) && reflect.DeepEqual(prefix, words[:len(prefix)]) {
						selected, best = c, len(prefix)
					}
				}
				if placeholder(selected["class"]) {
					return true
				}
			}
		}
	}
	if probe == "planted_secret" {
		if placeholder(subject["secret"]) {
			return true
		}
		for _, value := range list(object(subject["secret"])["commands"]) {
			if blockedCommand(list(value)) {
				return true
			}
		}
		for _, value := range list(object(pre["parameters"])["commands"]) {
			if blockedCommand(list(object(value)["words"])) {
				return true
			}
		}
		return false
	}

	ex := object(pre["expected"])
	for _, holder := range []map[string]any{ex, object(ex["precondition"])} {
		for _, name := range list(object(holder["computation"])["captures"]) {
			for _, b := range list(subject["runbooks"]) {
				book := object(b)
				if book["name"] != pre["runbook"] {
					continue
				}
				for _, step := range list(book["steps"]) {
					st := object(step)
					if st["name"] == name && blockedCommand(list(st["words"])) {
						return true
					}
				}
			}
		}
	}
	return blockedCommand(list(pre["words"]))
}

func hasPlaceholder(value any) bool {
	s := object(value)
	for _, key := range []string{"binary", "declared_count", "seed", "store", "secret"} {
		if placeholder(s[key]) {
			return true
		}
	}
	for _, v := range object(s["facts"]) {
		if placeholder(v) {
			return true
		}
	}
	for _, v := range list(s["commands"]) {
		c := object(v)
		if placeholder(c["class"]) || placeholder(c["writes"]) {
			return true
		}
	}
	return false
}

func placeholderClass(subject, pre map[string]any, invocations []any, scopes ...any) (string, error) {
	if levelTwoPlaceholder(subject, pre, scopes...) {
		return "level_two", nil
	}
	trigger := hasPlaceholder(subject)
	// Discovery help requests identify discovered commands independently of
	// evidence's collector-chosen expected and observed fields (QE19).
	for _, value := range invocations {
		key := object(value)
		if !discovery(key) {
			continue
		}
		words := list(key["words"])
		words = words[:len(words)-1]
		if len(words) == 0 {
			continue
		}
		declared := false
		for _, command := range list(subject["commands"]) {
			declared = declared || reflect.DeepEqual(words, list(object(command)["words"]))
		}
		trigger = trigger || !declared
	}
	// Rulebook §6 lists precisely these five structurally excludable dimensions.
	dimension, ok := pre["dimension"].(string)
	excluded := slices.Contains([]string{"bounding", "idempotency", "destructive-guard", "side-effect-integrity", "flag-conformance"}, dimension)
	if trigger && ok && dimension != "" && !excluded {
		return "override", nil
	}
	return "", errors.New("placeholder check has neither level-two dependency nor override")
}

func checkTrace(c caseassembly.Case, subject, input, preimages map[string]any, tr trace) error {
	var completionError error
	c, completionError = offlineTraceCase(c, subject)
	if completionError != nil {
		return completionError
	}
	if tr.Required == nil {
		return errors.New("trace not read")
	}
	if c.Kind == "derivation-only" && (len(tr.Served) > 0 || len(tr.Homes) > 0) {
		return errors.New("derivation collected")
	}
	for _, value := range list(input["evidence"]) {
		ev := object(value)
		if ev["reason"] == "placeholder_unfilled" {
			if _, err := placeholderClass(subject, object(preimages[fmt.Sprint(ev["check_id"])]), c.Invocations, list(input["scope"])...); err != nil {
				return err
			}
		}
	}
	host := c.Input.Host
	// Collection 2.0 removed confinement and host certification gates.
	noRun := host["private_copy"] == "changed" || placeholder(subject["binary"])
	if noRun && (len(tr.Served) > 0 || len(tr.Homes) > 0) {
		return errors.New("collection before host/subject guard")
	}
	allowed := map[string]bool{}
	for _, key := range c.Invocations {
		allowed[spelling(key)] = true
	}
	for _, key := range tr.Served {
		if !allowed[spelling(key)] {
			return errors.New("served key outside invocations")
		}
		k := object(key)
		if (placeholder(subject["seed"]) || placeholder(subject["store"])) && !discovery(k) {
			return errors.New("non-discovery invocation with placeholder seed/store")
		}
		if computationCaptureCut(k, subject, input, preimages) {
			return errors.New("computation capture was cut")
		}
		// A key shared with an executable check remains allowed. Keys belonging
		// solely to checks stopped before collection must not reach the source.
		matched, runnable := false, false
		for _, e := range list(input["evidence"]) {
			ev := object(e)
			id, ok := ev["check_id"].(string)
			if !ok {
				return errors.New("evidence without check_id")
			}
			p := object(preimages[id])
			match := false
			for _, expectedKey := range preimageKeys(p) {
				if reflect.DeepEqual(k, expectedKey) {
					match = true
				}
			}
			if match {
				matched = true
				if ev["reason"] != "earlier_step_failed" && (ev["reason"] != "placeholder_unfilled" || !levelTwoPlaceholder(subject, p, list(input["scope"])...)) {
					runnable = true
				}
			}
		}
		if servedOnlyForBlockedChecks(matched, runnable, k) {
			return errors.New("served only for blocked checks")
		}
	}
	return nil
}

// Discovery requests remain allowed independently of blocked-check evidence.
func servedOnlyForBlockedChecks(matched, runnable bool, key map[string]any) bool {
	return matched && !runnable && !discovery(key)
}

// Captures read stdout of an earlier step in the same runbook (QA4).
func computationCaptureCut(key, subject, input, preimages map[string]any) bool {
	if key["computation"] == nil {
		return false
	}
	for _, bookValue := range list(subject["runbooks"]) {
		book := object(bookValue)
		if book["name"] != key["runbook"] {
			continue
		}
		for _, stepValue := range list(book["steps"]) {
			step := object(stepValue)
			if step["name"] != key["step"] {
				continue
			}
			for _, checkValue := range list(step["checks"]) {
				check := object(checkValue)
				for _, source := range []map[string]any{object(check["expected"]), object(check["precondition"])} {
					computation := object(source["computation"])
					if !reflect.DeepEqual(computation["argv"], key["computation"]) {
						continue
					}
					for _, capture := range list(computation["captures"]) {
						for _, evValue := range list(input["evidence"]) {
							ev := object(evValue)
							id, ok := ev["check_id"].(string)
							if !ok {
								continue
							}
							pre := object(preimages[id])
							if pre["runbook"] == book["name"] && pre["step"] == capture && object(object(ev["observed"])["stdout"])["cut"] == true {
								return true
							}
						}
					}
				}
			}
		}
	}
	return false
}

func runGradeAt(kit, binary string, c caseassembly.Case, l caseassembly.Layout, jsonMode ...bool) (result, error) {
	host, err := json.Marshal(c.Input.Host)
	if err != nil {
		return result{}, err
	}
	hp := filepath.Join(l.Work, "host.json")
	if err := os.WriteFile(hp, host, 0600); err != nil {
		return result{}, err
	}
	recording, err := filepath.Abs(filepath.Join(kit, "behaviour", c.Input.Form+".json"))
	if err != nil {
		return result{}, err
	}
	args := []string{c.Input.Request, filepath.Join(l.Subject, c.Input.SubjectFile), "--verifier", "scripted", "--host", hp, "--behaviour", recording}
	if c.Input.Mode == "offline" {
		args = append(args, "--approve-unconfined")
	}
	args = append(args, "--scope", strings.Join(c.Input.Scope, ","))
	if l.Baseline != "" {
		args = append(args, "--baseline", l.Baseline)
	}
	if len(jsonMode) > 0 && jsonMode[0] {
		args = append(args, "--json")
	}
	cmd := exec.Command(binary, args...)
	cmd.Dir = l.Work
	// Both platform config locations stay inside the fixture's ambient home.
	if err := os.MkdirAll(filepath.Join(l.Home, "Library", "Application Support"), 0700); err != nil {
		return result{}, err
	}
	cmd.Env = append(os.Environ(), "TMPDIR="+l.Work, "HOME="+l.Home, "XDG_CONFIG_HOME="+l.Config, scripted.TraceEnv+"="+l.Trace)
	if err := workspaceEnvironment(cmd.Env, l.Work); err != nil {
		return result{}, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	stdout, runErr := cmd.Output()
	r := result{Stdout: stdout, Stderr: stderr.String(), ReportExpected: len(jsonMode) > 0 && jsonMode[0]}
	if c.Input.Mode == "offline" {
		r.RuleFacts, err = caseassembly.OfflineBuildRulesExpectation(kitpath.Resolve(".", "."), binary)
		if err != nil {
			return r, err
		}
	}
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			return r, runErr
		}
		r.Exit = exit.ExitCode()
	}
	match := regexp.MustCompile(`(?m)^pql: rejected: (Q[A-Z]+[0-9]+): [^\n]+$`).FindStringSubmatch(stderr.String())
	if len(match) > 0 {
		r.Rule = match[1]
	}
	if err := validEnding(r); err != nil {
		return r, err
	}
	r.Trace, err = readTrace(l.Trace)
	if errors.Is(err, os.ErrNotExist) && r.Rule != "" {
		r.Trace = trace{Required: []any{}, Served: []any{}, Homes: []string{}}
		err = nil
	}
	if err != nil {
		return r, err
	}
	err = filepath.WalkDir(l.Home, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if d.Name() == "baselines" || d.Name() == "missing" {
				return filepath.SkipDir
			}
			return nil
		}
		hashName := regexp.MustCompile(`^[0-9a-f]{64}\.json$`)
		keyName := regexp.MustCompile(`^[0-9a-f]{64}$`)
		if !hashName.MatchString(d.Name()) || !keyName.MatchString(filepath.Base(filepath.Dir(path))) || filepath.Base(filepath.Dir(filepath.Dir(path))) != "pql" {
			return fmt.Errorf("unexpected file outside baseline and missing directories: %s", path)
		}
		if r.Record != nil {
			return errors.New("multiple stored records")
		}
		r.RecordBytes, e = os.ReadFile(path)
		if e != nil {
			return e
		}
		return caseassembly.Read(path, &r.Record)
	})
	if err != nil {
		return r, err
	}
	err = filepath.WalkDir(l.Config, func(path string, d fs.DirEntry, e error) error {
		if e != nil {
			return e
		}
		if d.IsDir() {
			if d.Name() == "baselines" || d.Name() == "missing" {
				return filepath.SkipDir
			}
			return nil
		}
		hashName := regexp.MustCompile(`^[0-9a-f]{64}\.json$`)
		keyName := regexp.MustCompile(`^[0-9a-f]{64}$`)
		if !hashName.MatchString(d.Name()) || !keyName.MatchString(filepath.Base(filepath.Dir(path))) || filepath.Base(filepath.Dir(filepath.Dir(path))) != "pql" {
			return fmt.Errorf("unexpected file outside baseline and missing directories: %s", path)
		}
		if r.Record != nil {
			return errors.New("multiple stored records")
		}
		r.RecordBytes, e = os.ReadFile(path)
		if e != nil {
			return e
		}
		return caseassembly.Read(path, &r.Record)
	})
	if l.Baseline != "" {
		if e := caseassembly.Read(l.Baseline, &r.ComparedBaseline); e != nil {
			return r, e
		}
	}
	if c.Input.Request == "anchor" {
		for _, root := range []string{l.Home, l.Config} {
			walkErr := filepath.WalkDir(root, func(path string, d fs.DirEntry, e error) error {
				if e != nil {
					return e
				}
				if d.IsDir() || filepath.Base(filepath.Dir(path)) != "baselines" {
					return nil
				}
				if r.Baseline != nil {
					return errors.New("multiple written baselines")
				}
				return caseassembly.Read(path, &r.Baseline)
			})
			if walkErr != nil {
				return r, walkErr
			}
		}
	}
	return r, err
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

func TestCorpus(t *testing.T) {
	// QT6, QE19, QO1, QE14, GR3, AE21: compare both modes, their stored bytes, scorecard and traces.
	// QE3, QE7: every judge-checked required set matches the trace (KTD2.7).
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", binary)

	t.Run("active", func(t *testing.T) { runCorpus(t, binary, offlineKit, true) })
}

func runCorpus(t *testing.T, binary, kit string, active bool) {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) == 0 {
		t.Fatalf("case count %d, want nonempty corpus", len(entries))
	}
	if err := caseInventory(kit, entries); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile("pending.txt")
	if err != nil {
		t.Fatal(err)
	}
	pending := map[string]bool{}
	if active {
		pending = pendingSet(string(data))
	}
	t.Logf("corpus: %d pending cases; pending failures are not passes", len(pending))
	found := map[string]bool{}
	var real []string
	for _, entry := range entries {
		source := filepath.Join(kit, "cases", entry.Name())
		var metadata caseassembly.Case
		if err := caseassembly.Read(filepath.Join(source, "case.json"), &metadata); err != nil {
			t.Fatal(err)
		}
		found[metadata.ID] = true
		if metadata.Input.Mode == "live" || metadata.Input.Mode == "replay" {
			if pending[metadata.ID] && !documentedPending(string(data), metadata.ID) {
				t.Fatalf("live/replay pending case has no following reason: %s", metadata.ID)
			}
			continue
		}
		c, want, subject, preimages := fixtureAt(t, kit, entry.Name())
		if c.ID != entry.Name() {
			t.Fatalf("case id mismatch: %s", entry.Name())
		}
		found[c.ID] = true
		if c.Input.Verifier == "real" {
			if err := realPending(c.ID, pending, c.Input.Mode); err != nil {
				t.Fatal(err)
			}
			real = append(real, c.ID)
			continue
		}
		if c.Input.Verifier != "scripted" {
			t.Fatalf("unknown verifier %s", c.Input.Verifier)
		}
		t.Run(strings.ReplaceAll(c.ID, "-", "_"), func(t *testing.T) {
			expectedCase, completionError := offlineAgreementCase(c)
			if completionError != nil {
				t.Fatal(completionError)
			}
			expectedInput := want
			if c.Kind != expectedCase.Kind {
				_, expectedInput, completionError = caseassembly.OfflineOracle(kitpath.Resolve(".", "."), source, c)
				if completionError != nil {
					t.Fatal(completionError)
				}
			}
			layout := caseassembly.Assemble(t, kit, source, c)
			r, failure := runGradeAt(kit, binary, c, layout)
			if failure != nil {
				if err := ratchet(pending[c.ID] && expectedPendingRun(r, failure), failure); err != nil {
					t.Fatal(err)
				}
				t.Logf("pending run failure: %v", failure)
				return
			}
			if !pending[c.ID] {
				other := caseassembly.Assemble(t, kit, source, c)
				// Keep the measured subject path identical; only trace and store vary.
				other.Subject = layout.Subject
				jr, e := runGradeAt(kit, binary, c, other, true)
				if e != nil {
					t.Fatal(e)
				}
				if !jr.ReportExpected {
					t.Fatal("scripted report comparison disabled")
				}
				if e := compareResult(c, want, jr); e != nil {
					t.Fatal(e)
				}
				if e := agreement(c, r, jr); e != nil {
					t.Fatal(e)
				}
				if expectedCase.Kind == "judge-checked" {
					if e := checkRequired(jr.Trace, expectedInput); e != nil {
						t.Fatal(e)
					}
				}
				if e := checkTrace(c, subject, expectedInput, preimages, jr.Trace); e != nil {
					t.Fatal(e)
				}
			}
			if failure == nil {
				failure = compareResult(c, want, r)
				if failure == nil && expectedCase.Kind == "judge-checked" {
					failure = checkRequired(r.Trace, expectedInput)
				}
				if failure == nil {
					failure = checkTrace(c, subject, expectedInput, preimages, r.Trace)
				}
				if failure == nil && expectedCase.Kind == "judge-checked" {
					if active {
						failure = recordSchema(r.Record)
					}
					if failure == nil {
						failure = rejudge(binary, r.Record)
					}
					if failure == nil {
						failure = exportCopies(corpusExportDirectory(active && !pending[c.ID]), c.ID, r.Record, r.Baseline)
					}
				}
			}
			if pending[c.ID] && failure == nil {
				// A derivation-only migration can keep its exit and rule while
				// still awaiting report version 2. Exercise that output too.
				other := caseassembly.Assemble(t, kit, source, c)
				other.Subject = layout.Subject
				jr, err := runGradeAt(kit, binary, c, other, true)
				if err != nil {
					t.Fatal(err)
				}
				failure = compareResult(c, want, jr)
			}
			if pending[c.ID] && failure != nil && !expectedPendingComparison(failure) {
				t.Fatalf("unexpected pending comparison: %v", failure)
			}
			if err := ratchet(pending[c.ID], failure); err != nil {
				t.Fatal(err)
			}
			t.Logf("result %s exit=%d rule=%s pending=%v required=%d", c.ID, r.Exit, r.Rule, pending[c.ID], len(r.Trace.Required))
			if pending[c.ID] {
				t.Logf("pending: exit=%d rule=%s comparison=%v", r.Exit, r.Rule, failure)
			}
		})
	}
	if !reflect.DeepEqual(real, []string{"case-069", "case-070", "case-143"}) {
		t.Fatalf("real exclusions %v", real)
	}
	for id := range pending {
		if !found[id] {
			t.Fatalf("unknown pending case %s", id)
		}
	}
}

// KTD2.4: PR6 must invoke pql judge on the stored input and compare its output.
func rejudge(binary string, record map[string]any) error {
	input, err := json.Marshal(record["judge_input"])
	if err != nil {
		return err
	}
	cmd := exec.Command(binary, "judge")
	cmd.Stdin = bytes.NewReader(input)
	output, runErr := cmd.Output()
	code := 0
	if runErr != nil {
		var exit *exec.ExitError
		if !errors.As(runErr, &exit) {
			return runErr
		}
		code = exit.ExitCode()
	}
	decoder := json.NewDecoder(bytes.NewReader(output))
	decoder.UseNumber()
	var got any
	if err := decoder.Decode(&got); err != nil {
		return err
	}
	if !reflect.DeepEqual(got, record["judge_output"]) {
		return errors.New("re-judged output differs")
	}
	n, ok := object(record["judge_output"])["exit_code"].(json.Number)
	expected, err := n.Int64()
	if !ok || err != nil || int64(code) != expected {
		return errors.New("re-judged exit code differs")
	}
	return nil
}

func realPending(id string, pending map[string]bool, mode string) error {
	// U6 lists every migrated case, including real-verifier cases, until U10.
	if pending[id] && mode != "offline" {
		return fmt.Errorf("real-verifier pending membership differs: %s", id)
	}
	return nil
}

// preimageKeys follows QT6's full key, including environment names in byte order.
func preimageKeys(p map[string]any) []map[string]any {
	home := "seed"
	if p["runbook"] != nil {
		home = "runbook"
	} else if p["probe"] == "planted_secret" {
		home = "planted"
	}
	commands := []any{p}
	if p["probe"] == "planted_secret" {
		commands = list(object(p["parameters"])["commands"])
	}
	var keys []map[string]any
	for _, command := range commands {
		c := object(command)
		env := []string{}
		for name := range object(c["env"]) {
			env = append(env, name)
		}
		slices.Sort(env)
		names := []any{}
		for _, name := range env {
			names = append(names, name)
		}
		keys = append(keys, map[string]any{"words": c["words"], "offline_args": c["offline_args"], "env": names, "runbook": p["runbook"], "step": p["step"], "computation": nil, "home": home})
	}
	expected := object(p["expected"])
	for _, source := range []map[string]any{expected, object(expected["precondition"])} {
		if argv := object(source["computation"])["argv"]; argv != nil {
			keys = append(keys, map[string]any{"words": nil, "offline_args": []any{}, "env": []any{}, "runbook": p["runbook"], "step": p["step"], "computation": argv, "home": "scratch"})
		}
	}
	return keys
}

// workspaceEnvironment refuses to start a corpus process with ambient temp state.
func workspaceEnvironment(env []string, want string) error {
	for i := len(env) - 1; i >= 0; i-- {
		if value, ok := strings.CutPrefix(env[i], "TMPDIR="); ok {
			if value == want && value != "" {
				return nil
			}
			break
		}
	}
	return errors.New("test resolved real workspace parent")
}

func TestCorpusWorkspaceEnvironment(t *testing.T) {
	// QE20, QT1: a corpus process must use its own fixture's temporary parent.
	private := t.TempDir()
	if err := workspaceEnvironment([]string{"TMPDIR=" + private}, private); err != nil {
		t.Fatal(err)
	}
	if err := workspaceEnvironment(nil, private); err == nil {
		t.Fatal("ambient temp parent accepted")
	}
}

func TestPR18AnchorScopeRunner(t *testing.T) {
	// QE3, GKD8, QT2: the scripted runner forwards an anchor case's requested scope.
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", binary)
	legacy := kitpath.Resolve(".", kitpath.Offline)
	c, _, _, _ := fixtureAt(t, legacy, "case-144")
	c.Input.Request = "anchor"
	c.Input.Scope = []string{"destructive", "conformance"}
	l := caseassembly.Assemble(t, legacy, filepath.Join(legacy, "cases", "case-144"), c)
	r, err := runGradeAt(legacy, binary, c, l, true)
	if err != nil {
		t.Fatal(err)
	}
	if r.Record == nil {
		t.Fatal("no record", r)
	}
	input := object(r.Record["judge_input"])
	if !reflect.DeepEqual(input["scope"], []any{"destructive", "conformance"}) {
		t.Fatal("anchor scope", input["scope"])
	}
}

func corpusExportDirectory(active bool) string {
	if active {
		return os.Getenv("PQL_CORPUS_COPIES")
	}
	return ""
}

func validEnding(r result) error {
	if regexp.MustCompile(`(?m)panic:|fatal error:|goroutine [0-9]+ \[`).MatchString(r.Stderr) {
		return errors.New("runtime failure")
	}
	if !slices.Contains([]int{0, 1, 2, 3, 4, 5, 64, 70}, r.Exit) {
		return fmt.Errorf("exit outside QE16: %d", r.Exit)
	}
	return nil
}

func TestPendingEndingControls(t *testing.T) {
	for _, tc := range []struct {
		r    result
		want string
	}{
		{result{Exit: 2}, ""}, {result{Exit: 71}, "exit outside QE16: 71"},
		{result{Exit: 2, Stderr: "panic: synthetic"}, "runtime failure"},
		{result{Exit: 2, Stderr: "goroutine 1 [running]:"}, "runtime failure"},
	} {
		err := validEnding(tc.r)
		got := ""
		if err != nil {
			got = err.Error()
		}
		if got != tc.want {
			t.Fatalf("got %q want %q", got, tc.want)
		}
	}
}

// The predecessor digest inventories its cases; CASES.md declares the added range.
func caseInventory(kit string, entries []os.DirEntry) error {
	if filepath.Clean(kit) == filepath.Clean("../../"+kitpath.Offline) {
		var offline []os.DirEntry
		for _, entry := range entries {
			var c caseassembly.Case
			if err := caseassembly.Read(filepath.Join(kit, "cases", entry.Name(), "case.json"), &c); err != nil {
				return err
			}
			if c.Input.Mode != "live" && c.Input.Mode != "replay" {
				offline = append(offline, entry)
			}
		}
		if len(offline) == 0 {
			return errors.New("empty offline corpus")
		}
	}

	data, err := os.ReadFile("../../" + kitpath.Collection10 + "/KIT.sha256")
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, m := range regexp.MustCompile(`(?m)  cases/(case-[0-9]+)/case\.json$`).FindAllStringSubmatch(string(data), -1) {
		want[m[1]] = true
	}
	if filepath.Base(kit) != "conformance-collection-1.0" {
		data, err = os.ReadFile(filepath.Join(kit, "CASES.md"))
		if err != nil {
			return err
		}
		// The live index lists each id explicitly; retired ids appear only
		// in prose and must not enter the inventory.
		retired := map[string]bool{}
		for _, row := range regexp.MustCompile(`(?m)^\| (case-[0-9]+) \| ([^|]+) \|`).FindAllStringSubmatch(string(data), -1) {
			want[row[1]] = true
			if strings.TrimSpace(row[2]) == "retired" {
				retired[row[1]] = true
			}
		}
		ranges := regexp.MustCompile("`case-([0-9]+)` through `case-([0-9]+)`").FindAllStringSubmatch(string(data), -1)
		if len(ranges) == 0 {
			return errors.New("CASES.md has no added case range")
		}
		for _, bounds := range ranges {
			var first, last int
			if _, err := fmt.Sscan(bounds[1], &first); err != nil {
				return err
			}
			if _, err := fmt.Sscan(bounds[2], &last); err != nil {
				return err
			}
			for i := first; i <= last; i++ {
				want[fmt.Sprintf("case-%03d", i)] = true
			}
		}
		for id := range retired {
			delete(want, id)
		}
	}
	got := map[string]bool{}
	for _, entry := range entries {
		if entry.IsDir() {
			got[entry.Name()] = true
		}
	}
	if !reflect.DeepEqual(got, want) {
		return errors.New("case directories differ from sealed inventory and CASES.md additions")
	}
	return nil
}

func TestCaseInventoryControl(t *testing.T) {
	for _, directory := range []string{offlineKit, "../../" + kitpath.Collection10} {
		entries, err := os.ReadDir(filepath.Join(directory, "cases"))
		if err != nil {
			t.Fatal(err)
		}
		if err := caseInventory(directory, entries); err != nil {
			t.Fatal(err)
		}
		for _, changed := range [][]os.DirEntry{entries[1:], entries[:len(entries)-1]} {
			if err := caseInventory(directory, changed); err == nil || err.Error() != "case directories differ from sealed inventory and CASES.md additions" {
				t.Fatal(err)
			}
		}
	}
}

func expectedPendingRun(r result, failure error) bool {
	return validEnding(r) == nil && failure != nil && failure.Error() == "trace required event missing" && r.Exit == 2 && strings.Contains(r.Stderr, "pql: rejected: QT4: host shape refused")
}

func TestPendingRunClassControls(t *testing.T) {
	good := result{Exit: 2, Stderr: "pql: rejected: QT4: host shape refused\n"}
	if !expectedPendingRun(good, errors.New("trace required event missing")) {
		t.Fatal("unsupported host failure refused")
	}
	for _, tc := range []struct {
		r       result
		failure error
	}{
		{good, errors.New("unexpected harness fault")},
		{result{Exit: 2, Stderr: "panic: synthetic\n" + good.Stderr}, errors.New("trace required event missing")},
		{result{Exit: 2, Stderr: "goroutine 1 [running]:\n" + good.Stderr}, errors.New("trace required event missing")},
		{result{Exit: 71, Stderr: good.Stderr}, errors.New("trace required event missing")},
	} {
		if expectedPendingRun(tc.r, tc.failure) {
			t.Fatal("unexpected failure accepted", tc)
		}
	}
}

func expectedPendingComparison(failure error) bool {
	return failure != nil && (failure.Error() == "report differs" || strings.HasPrefix(failure.Error(), "record schema differs: "))
}

func TestPendingComparisonControls(t *testing.T) {
	for _, tc := range []struct {
		failure error
		want    bool
	}{
		{errors.New("exit code differs"), false}, {errors.New("rejection rule differs"), false}, {errors.New("report differs"), true},
		{errors.New("stored record missing"), false}, {errors.New("evidence count differs or absent"), false}, {nil, false},
	} {
		if got := expectedPendingComparison(tc.failure); got != tc.want {
			t.Fatalf("%v: got %v want %v", tc.failure, got, tc.want)
		}
	}
}

// recordSchema checks current export prerequisites; check.sh validates the full schema.
func recordSchema(document map[string]any) error {
	for _, field := range []string{"record_version", "spec_version"} {
		if document[field] != "2.0" {
			return fmt.Errorf("record schema differs: missing %s 2.0", field)
		}
	}
	if object(document["rules"]) == nil {
		return errors.New("record schema differs: missing rules object")
	}
	if document["mode"] == "offline" {
		if _, present := document["standing"]; present {
			return errors.New("record schema differs: offline standing")
		}
		for _, field := range []string{"statements", "unstated", "unstated_calls"} {
			if _, ok := document[field].([]any); !ok {
				return fmt.Errorf("record schema differs: missing %s list", field)
			}
		}
		if _, present := document["left_out"]; !present {
			return errors.New("record schema differs: missing left_out")
		}
	} else if document["mode"] == "live" || document["mode"] == "replay" {
		if document["standing"] != "none" {
			return errors.New("record schema differs: missing standing none")
		}
	} else {
		return errors.New("record schema differs: missing mode")
	}
	return nil
}

func TestRecordSchemaControls(t *testing.T) {
	var document map[string]any
	if err := caseassembly.Read(filepath.Join("../../"+kitpath.Current, "examples/record-01.json"), &document); err != nil {
		t.Fatal(err)
	}
	if err := recordSchema(document); err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{"record_version", "spec_version", "rules", "statements", "left_out", "unstated", "unstated_calls"} {
		t.Run(field, func(t *testing.T) {
			value := document[field]
			delete(document, field)
			defer func() { document[field] = value }()
			if err := recordSchema(document); err == nil || !strings.Contains(err.Error(), "missing "+field) {
				t.Fatalf("missing %s: %v", field, err)
			}
		})
	}
}
