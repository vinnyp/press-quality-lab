package docrefs

import (
	"encoding/csv"
	"os"
	"os/exec"
	"reflect"
	"regexp"
	"sort"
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
	for _, tags := range []string{"scripted", "necessity_test", "scripted,necessity_test"} {
		for _, tool := range []string{"vet", "staticcheck", "errcheck", "exhaustive", "test"} {
			want = append(want, tool+"-"+tags)
		}
	}
	for _, tool := range []string{"vet", "staticcheck", "errcheck", "test"} {
		want = append(want, tool+"-steering-probe")
	}
	for _, tags := range []string{"plain", "scripted", "necessity_test", "scripted,necessity_test"} {
		for _, tool := range []string{"darwin-build", "darwin-vet", "darwin-staticcheck", "darwin-errcheck", "darwin-exhaustive", "linux-vet", "linux-staticcheck", "linux-errcheck", "linux-exhaustive", "darwin-evidence-compile"} {
			want = append(want, tool+"-"+tags)
		}
	}
	want = append(want, "darwin-amd64-build", "darwin-amd64-vet")
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("gate inventory: got %v, want %v", all, want)
	}
	var union []string
	parts := []string{"lint", "test", "test-scripted", "test-necessity_test", "test-scripted,necessity_test", "test-steering-probe"}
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
	all := listedSteps(t, "check.sh", "CHECK_PART", "all", false)
	want := strings.Fields("gate build uv-deps kit judge-cases collection-legacy-kit-1.0 collection-legacy-kit-1.1 collection-legacy-kit-1.2 collection-state collection-kit collection-schemas collection-controls cases collection-draft live-coverage promotion-tests migration-tests recording-tests steering-captures steering-oracle engine-recording-schemas jcs-vectors ids-tests ratchet-prediction ratchet-prediction-file behaviour ids-cross-check outcomes engine-baselines corpus-schema-controls ratchet-audit-schema corpus-records export rule-growth")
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
		"PYTHONDONTWRITEBYTECODE=1 uv run --offline --with jsonschema==4.23.0 python -I -B -c 'import jsonschema, referencing'",
	} {
		if !strings.Contains(text, "\n"+line+"\n") {
			t.Errorf("missing prerequisite: %s", line)
		}
	}
	for _, tags := range []string{"scripted", "scripted,necessity_test"} {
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
