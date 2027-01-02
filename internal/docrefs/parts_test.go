package docrefs

import (
	"encoding/csv"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"testing"
)

func listedSteps(t *testing.T, script, variable, part string, skip bool) []string {
	t.Helper()
	cmd := exec.Command("bash", "../../"+script, "--list-steps")
	cmd.Env = os.Environ()
	// Replace inherited selectors so each scenario names its whole input.
	for _, key := range []string{"GATE_PART", "CHECK_PART", "CHECK_SKIP_GATE", "PQL_LIST_ONLY"} {
		var kept []string
		for _, value := range cmd.Env {
			if !strings.HasPrefix(value, key+"=") {
				kept = append(kept, value)
			}
		}
		cmd.Env = kept
	}
	cmd.Env = append(cmd.Env, variable+"="+part, "PQL_LIST_ONLY=1")
	if skip {
		cmd.Env = append(cmd.Env, "CHECK_SKIP_GATE=1")
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%s %s: %v: %s", script, part, err, out)
	}
	return strings.Fields(string(out))
}

func TestGateParts(t *testing.T) {
	all := listedSteps(t, "gate.sh", "GATE_PART", "all", false)
	// Inventory predates the split; a partition must not silently lose a step.
	want := []string{"build", "vet", "staticcheck", "exhaustive", "errcheck", "test"}
	for _, tags := range []string{"scripted"} {
		for _, tool := range []string{"vet", "staticcheck", "errcheck", "exhaustive", "test"} {
			want = append(want, tool+"-"+tags)
		}
	}
	want = append(want, "vet-real_cases", "staticcheck-real_cases")
	for _, tags := range []string{"plain", "scripted"} {
		for _, tool := range []string{"darwin-build", "darwin-vet", "darwin-staticcheck", "darwin-errcheck", "darwin-exhaustive", "linux-vet", "linux-staticcheck", "linux-errcheck", "linux-exhaustive", "darwin-evidence-compile"} {
			want = append(want, tool+"-"+tags)
		}
	}
	want = append(want, "darwin-amd64-build", "darwin-amd64-vet")
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("gate inventory: got %v, want %v", all, want)
	}
	var union []string
	parts := []string{"lint", "test", "test-scripted"}
	gate, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^  all\|([^)]*)\) ;;`).FindStringSubmatch(string(gate))
	if match == nil {
		t.Fatal("gate part list absent")
	}
	declared := strings.Split(match[1], "|")
	matrix := regexp.MustCompile(`(?m)^        part: \[(.*)\]$`).FindStringSubmatch(ciWorkflow(t))
	if matrix == nil {
		t.Fatal("matrix part list absent")
	}
	reader := csv.NewReader(strings.NewReader(matrix[1]))
	reader.TrimLeadingSpace = true
	workflowParts, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(parts)
	sort.Strings(declared)
	sort.Strings(workflowParts)
	if !reflect.DeepEqual(parts, declared) || !reflect.DeepEqual(parts, workflowParts) {
		t.Fatalf("gate parts: expected %v, script %v, workflow %v", parts, declared, workflowParts)
	}
	for _, part := range parts {
		steps := listedSteps(t, "gate.sh", "GATE_PART", part, false)
		if len(steps) == 0 {
			t.Fatalf("empty part %s", part)
		}
		union = append(union, steps...)
	}
	sort.Strings(all)
	sort.Strings(union)
	if !reflect.DeepEqual(all, union) {
		t.Fatalf("gate partition: got %v, want %v", union, all)
	}
}

func TestCheckParts(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	match := regexp.MustCompile(`(?m)^case "\$PART" in ([^)]*)\) ;;`).FindStringSubmatch(string(data))
	if match == nil {
		t.Fatal("check part list absent")
	}
	var declared []string
	for _, part := range strings.Split(match[1], "|") {
		if part != "all" && part != "kits" && part != "corpus" {
			declared = append(declared, part)
		}
	}
	matrix := regexp.MustCompile(`(?ms)^  cases-part:\n.*?^        part: \[(.*?)\]$`).FindStringSubmatch(ciWorkflow(t))
	if matrix == nil {
		t.Fatal("cases matrix part list absent")
	}
	reader := csv.NewReader(strings.NewReader(matrix[1]))
	reader.TrimLeadingSpace = true
	workflowParts, err := reader.Read()
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(declared, workflowParts) {
		t.Fatalf("check parts: script %v, workflow %v", declared, workflowParts)
	}
	all := listedSteps(t, "check.sh", "CHECK_PART", "all", false)
	want := strings.Fields("gate build uv-deps current-judge-controls judge-cases current-judge-kit current-conformance-kit current-steering-kit collection-state conformance-kit conformance-schemas conformance-controls conformance-cases steering-kit steering-schemas steering-controls steering-cases collection-draft live-coverage approved-tests collection-gate-tests version-changes recording-tests steering-captures steering-oracle steering-grade-scripts engine-recording-schemas jcs-vectors ids-tests engine-baselines corpus-schema-controls corpus-records export history mistakes rule-growth")
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("check inventory: got %v, want %v", all, want)
	}
	corpus := listedSteps(t, "check.sh", "CHECK_PART", "corpus", false)
	if !reflect.DeepEqual(corpus, []string{"build", "uv-deps", "collection-state", "corpus-records"}) {
		t.Fatalf("corpus prerequisites: %v", corpus)
	}
	kits := listedSteps(t, "check.sh", "CHECK_PART", "kits", true)
	// Build, Python dependencies and active-kit state are shared prerequisites.
	union := append([]string{"gate"}, kits...)
	for _, step := range corpus {
		if step != "build" && step != "uv-deps" && step != "collection-state" {
			union = append(union, step)
		}
	}
	sort.Strings(all)
	sort.Strings(union)
	if !reflect.DeepEqual(all, union) {
		t.Fatalf("check partition: got %v, want %v", union, all)
	}
	first := strings.Fields("build uv-deps current-judge-controls judge-cases current-judge-kit current-conformance-kit current-steering-kit collection-state conformance-kit conformance-schemas conformance-controls conformance-cases approved-tests")
	second := strings.Fields("build uv-deps collection-state collection-draft live-coverage collection-gate-tests version-changes recording-tests steering-captures steering-oracle steering-grade-scripts engine-recording-schemas jcs-vectors ids-tests engine-baselines corpus-schema-controls export history mistakes rule-growth")
	seen := map[string]int{}
	for i, part := range []string{"kits-1", "kits-2", "kits-3"} {
		steps := listedSteps(t, "check.sh", "CHECK_PART", part, true)
		expected := [][]string{first, second, strings.Fields("build uv-deps collection-state steering-kit steering-schemas steering-controls steering-cases")}[i]
		if !reflect.DeepEqual(steps, expected) {
			t.Fatalf("%s: got %v, want %v", part, steps, expected)
		}
		local := map[string]bool{}
		for _, step := range steps {
			if local[step] {
				t.Fatalf("duplicate %s in %s", step, part)
			}
			local[step] = true
			seen[step]++
		}
	}
	for _, step := range kits {
		count := 1
		if step == "build" || step == "uv-deps" || step == "collection-state" {
			count = 3
		}
		if seen[step] != count {
			t.Fatalf("kits step %s count %d, want %d", step, seen[step], count)
		}
		delete(seen, step)
	}
	if len(seen) != 0 {
		t.Fatalf("extra shard steps: %v", seen)
	}
	for _, part := range []string{"corpus-1", "corpus-2", "corpus-3", "corpus-4"} {
		if steps := listedSteps(t, "check.sh", "CHECK_PART", part, true); !reflect.DeepEqual(steps, corpus) {
			t.Fatalf("%s: %v, want %v", part, steps, corpus)
		}
	}

	skip := listedSteps(t, "check.sh", "CHECK_PART", "all", true)
	if !reflect.DeepEqual(skip, want[1:]) {
		t.Fatalf("skip gate: %v", skip)
	}
}

func TestUnknownParts(t *testing.T) {
	for _, tc := range []struct{ script, variable string }{{"gate.sh", "GATE_PART"}, {"check.sh", "CHECK_PART"}} {
		t.Run(strings.TrimSuffix(tc.script, ".sh"), func(t *testing.T) {
			t.Setenv(tc.variable, "unknown")
			t.Setenv("PQL_LIST_ONLY", "1")
			out, err := exec.Command("bash", "../../"+tc.script, "--list-steps").CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 2 || !strings.Contains(string(out), "unknown part 'unknown'") {
				t.Fatalf("got %v: %s", err, out)
			}
		})
	}
}

func TestCheckPrerequisites(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, line := range []string{
		"env -u GATE_PART ./gate.sh",
		"PYTHONDONTWRITEBYTECODE=1 uv run --with jsonschema==4.23.0 python -I -B -c 'import jsonschema, referencing'",
	} {
		if !strings.Contains(text, "\n"+line+"\n") {
			t.Errorf("missing prerequisite: %s", line)
		}
	}
	for _, tags := range []string{"scripted"} {
		line := "PQL_REQUIRE_RECORDING_SCHEMA=1 GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local uv run --offline --with jsonschema==4.23.0 -- go test -tags " + tags + " ./cmd/pql -run '^(TestLiveWalkingScorecard|TestLiveWalkingScorecardEchoBaseURL|TestLiveSourceRealRelay)$' -count=1 -timeout=30m"
		if !strings.Contains(text, "\n"+line+"\n") {
			t.Errorf("missing recording schema build: %s", tags)
		}
	}
}

func TestGateSuccessMessages(t *testing.T) {
	data, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	start := strings.LastIndex(text, "if [[ \"$LIST_STEPS\" == 0 ]]")
	if start < 0 {
		t.Fatal("success block absent")
	}
	for _, row := range []struct{ part, want string }{
		{"all", "GATE PASSED\n"}, {"lint", "GATE PASSED (part lint)\n"},
	} {
		cmd := exec.Command("bash", "-c", text[start:])
		cmd.Env = append(os.Environ(), "LIST_STEPS=0", "PART="+row.part)
		out, err := cmd.CombinedOutput()
		if err != nil || string(out) != row.want {
			t.Fatalf("%s: %v: %q, want %q", row.part, err, out, row.want)
		}
	}
}

func TestCheckCorpusDefaultArguments(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ marker, want string }{
		{" PQL_LIVE_CORPUS=1 PQL_CORPUS_COPIES=", "--offline --with jsonschema==4.23.0 -- go test -count=1 -tags scripted ./internal/corpusrunner -timeout=45m"},
		{" PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py", "--offline --with jsonschema==4.23.0 python -I -B scripts/validate-corpus-records.py --kit kit --pending internal/corpusrunner/pending.txt --copies copies/conformance"},
	} {
		var line string
		for _, candidate := range strings.Split(string(data), "\n") {
			if strings.HasPrefix(candidate, row.marker) {
				line = candidate
			}
		}
		if line == "" {
			t.Fatalf("corpus command absent: %s", row.marker)
		}
		// Run the actual command with empty optional arrays, as all and corpus do.
		// The stand-in prints arguments without building or validating anything.
		script := "selection=(); shard=(); corpus_copies=copies; COLLECTION_KIT=kit; ROOT=root; uv() { shift; printf '%s\\n' \"$@\"; }; " + line
		out, err := exec.Command("bash", "-euc", script).CombinedOutput()
		if err != nil || !reflect.DeepEqual(strings.Fields(string(out)), strings.Fields(row.want)) {
			t.Fatalf("default corpus arguments: %v: %s, want %s", err, out, row.want)
		}
	}
}

// TestCheckSteeringRecordParts evaluates only the condition guarding validation.
func TestCheckSteeringRecordParts(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?ms)^check_corpus_records\(\) \{\n(.*?)^\}`).FindStringSubmatch(string(data))
	if block == nil {
		t.Fatal("corpus-records block absent")
	}
	condition := regexp.MustCompile(`(?m)^ if (\[\[.*\]\]); then\n.*test_validate_steering_records\.py$`).FindStringSubmatch(block[1])
	if condition == nil {
		t.Fatal("steering records validation condition absent")
	}
	for _, part := range []string{"all", "corpus", "kits", "kits-1", "kits-2", "kits-3", "corpus-1", "corpus-2", "corpus-3", "corpus-4"} {
		t.Run(strings.ReplaceAll(part, "-", "_"), func(t *testing.T) {
			cmd := exec.Command("bash", "-euc", "PART=$1; if "+condition[1]+"; then printf true; else printf false; fi", "condition", part)
			out, err := cmd.CombinedOutput()
			if err != nil {
				t.Fatalf("evaluate condition: %v: %s", err, out)
			}
			want := "false"
			if part == "all" || part == "corpus" || part == "corpus-3" {
				want = "true"
			}
			if string(out) != want {
				t.Fatalf("steering records validation for %s: got %s, want %s", part, out, want)
			}
		})
	}
}

// Every standalone Python test must have an executable entry in a check or Go test.
func pythonTestRunProblems(root string) ([]string, error) {
	scripts, err := filepath.Glob(filepath.Join(root, "scripts/test_*.py"))
	if err != nil {
		return nil, err
	}
	if len(scripts) == 0 {
		return []string{"no scripts/test_*.py found"}, nil
	}
	runs := map[string]bool{}
	command := regexp.MustCompile(`\bpython(?:3)?[ \t]+-I[ \t]+-B[ \t]+(?:scripts/|.*?-p[ \t]+)(test_[A-Za-z0-9_]+\.py)(?:[ \t]|$)`)
	for _, name := range []string{"check.sh", "gate.sh", "scan.sh"} {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			return nil, err
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.SplitN(line, "#", 2)[0]
			for _, match := range command.FindAllStringSubmatch(line, -1) {
				runs[match[1]] = true
			}
		}
	}
	err = filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if entry.Name() == ".git" {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(path, "_test.go") {
			return nil
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, nil, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(node ast.Node) bool {
			call, ok := node.(*ast.CallExpr)
			if !ok {
				return true
			}
			selector, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || selector.Sel.Name != "Command" {
				return true
			}
			owner, ok := selector.X.(*ast.Ident)
			if !ok || owner.Name != "exec" || len(call.Args) < 4 {
				return true
			}
			var args []string
			for _, arg := range call.Args {
				literal, ok := arg.(*ast.BasicLit)
				if !ok || literal.Kind != token.STRING {
					return true
				}
				value, err := strconv.Unquote(literal.Value)
				if err != nil {
					return true
				}
				args = append(args, value)
			}
			if (args[0] == "python3" || args[0] == "python") && args[1] == "-I" && args[2] == "-B" {
				runs[filepath.Base(args[3])] = true
			}
			return true
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	var problems []string
	for _, script := range scripts {
		if !runs[filepath.Base(script)] {
			problems = append(problems, fmt.Sprintf("scripts/%s is not run by a check or Go test", filepath.Base(script)))
		}
	}
	return problems, nil
}

func TestPythonTestsAreRun(t *testing.T) {
	problems, err := pythonTestRunProblems("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, problem := range problems {
		t.Error(problem)
	}
}

func TestPythonTestRunControls(t *testing.T) {
	for _, row := range []struct {
		name, shell, goTest string
		script              bool
		want                []string
	}{
		{"shell", "python3 -I -B scripts/test_proof.py\n", "", true, nil},
		{"discover", "python3 -I -B -m unittest discover -s scripts -p test_proof.py\n", "", true, nil},
		{"go_test", "", `package fixture; import "os/exec"; func TestProof() { exec.Command("python3", "-I", "-B", "../../scripts/test_proof.py") }`, true, nil},
		{"unrun", "", "", true, []string{"scripts/test_proof.py is not run by a check or Go test"}},
		{"shell_comment", "# python3 -I -B scripts/test_proof.py\n", "", true, []string{"scripts/test_proof.py is not run by a check or Go test"}},
		{"go_comment", "", "package fixture\n// exec.Command(\"python3\", \"-I\", \"-B\", \"../../scripts/test_proof.py\")\n", true, []string{"scripts/test_proof.py is not run by a check or Go test"}},
		{"empty", "", "", false, []string{"no scripts/test_*.py found"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			root := t.TempDir()
			if err := os.Mkdir(filepath.Join(root, "scripts"), 0700); err != nil {
				t.Fatal(err)
			}
			files := map[string]string{"check.sh": row.shell, "gate.sh": "", "scan.sh": "", "proof_test.go": row.goTest}
			if row.goTest == "" {
				files["proof_test.go"] = "package fixture\n"
			}
			if row.script {
				files["scripts/test_proof.py"] = ""
			}
			for name, data := range files {
				if err := os.WriteFile(filepath.Join(root, name), []byte(data), 0600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := pythonTestRunProblems(root)
			if err != nil || !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %v, %v; want %v", got, err, row.want)
			}
		})
	}
}

// QT6 QE19: the current conformance runner must judge offline inputs as well
// as live/replay; its default mode intentionally selects live/replay only.
func TestCheckCurrentCaseModes(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	block := regexp.MustCompile(`(?ms)^check_collection_validation\(\) \{\n.*?^}\n`).FindString(string(data))
	if block == "" {
		t.Fatal("collection validation absent")
	}
	root := t.TempDir()
	if err := os.Mkdir(filepath.Join(root, "cases"), 0700); err != nil {
		t.Fatal(err)
	}
	script := `set -euo pipefail
 ROOT=$1
 PART=all
 kit_families=(conformance)
 kit_paths=(.)
 kit_roots=("$ROOT")
 kit_drafts=(1)
 CONFORMANCE_KIT="$ROOT"
 step() { :; }
 python3() { :; }
 shasum() { :; }
 uv() { printf '%s\n' "$*"; }
 ` + block + "\ncheck_collection_validation\n"
	cmd := exec.Command("bash", "-c", script, "case-modes", root)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("%v: %s", err, out)
	}
	lines := strings.Split(string(out), "\n")
	live, offline := 0, 0
	for _, line := range lines {
		if !strings.Contains(line, "runner.py --cases cases") {
			continue
		}
		if !strings.Contains(line, "--judge") {
			t.Fatal("case run lacks judge", line)
		}
		if strings.Contains(line, "--mode offline") {
			offline++
		} else {
			live++
		}
	}
	if live != 1 || offline != 1 {
		t.Fatalf("current case modes: live=%d offline=%d: %s", live, offline, out)
	}
}

// The export tests must compile in the released test build. This also pins the
// exact population the independent validator requires, so a renamed test cannot
// silently disappear from check.sh's export step.
func TestCheckBaselineExportCommand(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	want := ` PQL_BASELINE_EXPORTS="$baseline_copies" go test ./internal/grade -run '^(TestPR17Anchor|TestPR17AE19|TestPR17AE31|TestPR17AE33Lifecycle|TestPR17OutsideScopeList|TestPR17AnchorFaultOutput)$' -count=1`
	var got string
	for _, line := range strings.Split(string(data), "\n") {
		if strings.HasPrefix(line, ` PQL_BASELINE_EXPORTS=`) {
			if got != "" {
				t.Fatal("duplicate baseline export command")
			}
			got = line
		}
	}
	if got != want {
		t.Fatalf("baseline export command: %q; want %q", got, want)
	}
}

// Execute the shell functions so a command left only in a comment or an
// uncalled function cannot satisfy the corpus inventory.
func corpusCommandProblems(t *testing.T, text string) []string {
	t.Helper()
	root := t.TempDir()
	calls := filepath.Join(root, "calls")
	stub := "#!/bin/sh\nprintf '%s\n' \"$*\" >> \"$PQL_PYTHON_CALLS\"\n"
	if err := os.WriteFile(filepath.Join(root, "python3"), []byte(stub), 0700); err != nil {
		t.Fatal(err)
	}
	var problems []string
	for _, row := range []struct{ function, step, want string }{
		{"check_collection_gate_tests", "collection-gate-tests", "-I -B scripts/test_collection_gate.py\n-I -B scripts/test_check_history.py\n-I -B scripts/test_version_changes.py\n-I -B scripts/test_check_case_twins.py\n-I -B scripts/test_check_case_ids.py\n-I -B scripts/check-case-twins.py\n-I -B scripts/check-case-ids.py\n"},
		{"check_version_changes", "version-changes", "-I -B scripts/version-changes.py\n"},
		{"check_history", "history", "-I -B scripts/check-history.py\n"},
	} {
		line := "run_step " + row.step + " " + row.function
		if strings.Count("\n"+text, "\n"+line+"\n") != 1 {
			problems = append(problems, "missing or duplicate "+line)
		}
		block := regexp.MustCompile(`(?ms)^` + row.function + `\(\) \{\n.*?^}\n`).FindString(text)
		if block == "" {
			problems = append(problems, "missing function "+row.function)
			continue
		}
		if err := os.WriteFile(calls, nil, 0600); err != nil {
			t.Fatal(err)
		}
		cmd := exec.Command("bash", "-euc", "step() { :; };\n"+block+"\n"+row.function)
		cmd.Env = append(os.Environ(), "PATH="+root+string(os.PathListSeparator)+os.Getenv("PATH"), "PQL_PYTHON_CALLS="+calls)
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("%s: %v: %s", row.function, err, out)
		}
		got, err := os.ReadFile(calls)
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != row.want {
			t.Logf("%s calls: %q; want %q", row.function, got, row.want)
			problems = append(problems, "unexpected calls in "+row.function)
		}
	}
	return problems
}

func TestCheckCorpusCommands(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	if problems := corpusCommandProblems(t, string(data)); len(problems) != 0 {
		t.Fatal(problems)
	}
	want := ` PYTHONDONTWRITEBYTECODE=1 uv run --offline --with=jsonschema==4.23.0 python -I -B runner.py --draft`
	block := strings.SplitN(strings.SplitN(string(data), "step collection-schemas ", 2)[1], "step collection-controls ", 2)[0]
	if !strings.Contains(block, "\n"+want+"\n") {
		t.Fatal("collection-schemas must validate the active draft")
	}
}

func TestCheckCorpusCommandControls(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, row := range []struct{ line, problem string }{
		{"PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-twins.py", "unexpected calls in check_collection_gate_tests"},
		{"PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-case-ids.py", "unexpected calls in check_collection_gate_tests"},
		{"PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/check-history.py", "unexpected calls in check_history"},
		{"run_step collection-gate-tests check_collection_gate_tests", "missing or duplicate run_step collection-gate-tests check_collection_gate_tests"},
		{"PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/version-changes.py", "unexpected calls in check_version_changes"},
		{"run_step version-changes check_version_changes", "missing or duplicate run_step version-changes check_version_changes"},
		{"run_step history check_history", "missing or duplicate run_step history check_history"},
	} {
		line := row.line
		t.Run(strings.NewReplacer("-", "_", ".", "_", " ", "_").Replace(line), func(t *testing.T) {
			if strings.Count(text, "\n"+line+"\n") != 1 {
				t.Fatal("control target absent or duplicated")
			}
			mutant := strings.Replace(text, "\n"+line+"\n", "\n", 1)
			if problems := corpusCommandProblems(t, mutant); !reflect.DeepEqual(problems, []string{row.problem}) {
				t.Fatalf("removed %s: got %v; want %s", line, problems, row.problem)
			}
		})
	}
}

func TestCheckMistakesCommand(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	want := "GOPROXY=off GOFLAGS=-mod=readonly GOTOOLCHAIN=local go run ./cmd/pql-mistakes --check"
	count := 0
	for _, line := range strings.Split(string(data), "\n") {
		if line == want {
			count++
		}
	}
	if count != 1 {
		t.Fatalf("want exactly one %q; got %d", want, count)
	}
}

// A report that cannot compare (2) blocks the check just like missing evidence
// for a changed rule (1). Execute the function with each actual process status.
func versionChangesExitProblems(t *testing.T, text string) []string {
	t.Helper()
	block := regexp.MustCompile(`(?ms)^check_version_changes\(\) \{\n.*?^}\n`).FindString(text)
	if block == "" {
		return []string{"missing version changes function"}
	}
	var problems []string
	for _, status := range []int{0, 1, 2} {
		script := fmt.Sprintf("step() { :; }; python3() { return %d; };\n", status) + block + "\ncheck_version_changes\nprintf reached\n"
		cmd := exec.Command("bash", "-euc", script)
		out, err := cmd.CombinedOutput()
		got := 0
		if err != nil {
			exit, ok := err.(*exec.ExitError)
			if !ok {
				t.Fatal(err)
			}
			got = exit.ExitCode()
		}
		wantOutput := ""
		if status == 0 {
			wantOutput = "reached"
		}
		if got != status || string(out) != wantOutput {
			problems = append(problems, fmt.Sprintf("report exit %d: got %d %q", status, got, out))
		}
	}
	return problems
}

func TestCheckVersionChangesExit(t *testing.T) {
	data, err := os.ReadFile("../../check.sh")
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if problems := versionChangesExitProblems(t, text); len(problems) != 0 {
		t.Fatal(problems)
	}
	line := "PYTHONDONTWRITEBYTECODE=1 python3 -I -B scripts/version-changes.py"
	for _, status := range []int{1, 2} {
		t.Run(fmt.Sprintf("ignored_exit_%d", status), func(t *testing.T) {
			replacement := fmt.Sprintf(`%s || { code=$?; if [[ "$code" == %d ]]; then :; else return "$code"; fi; }`, line, status)
			mutant := strings.Replace(text, line+"\n", replacement+"\n", 1)
			want := []string{fmt.Sprintf("report exit %d: got 0 %q", status, "reached")}
			if got := versionChangesExitProblems(t, mutant); !reflect.DeepEqual(got, want) {
				t.Fatalf("got %v; want %v", got, want)
			}
		})
	}
}
