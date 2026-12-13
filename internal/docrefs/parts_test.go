package docrefs

import (
	"os"
	"os/exec"
	"reflect"
	"sort"
	"strings"
	"testing"
)

func listedSteps(t *testing.T, script, variable, part string, skip bool) []string {
	t.Helper()
	cmd := exec.Command("bash", "../../"+script, "--list-steps")
	cmd.Env = os.Environ()
	// Replace inherited selectors so each scenario names its whole input.
	for _, key := range []string{"GATE_PART", "CHECK_PART", "CHECK_SKIP_GATE"} {
		var kept []string
		for _, value := range cmd.Env {
			if !strings.HasPrefix(value, key+"=") {
				kept = append(kept, value)
			}
		}
		cmd.Env = kept
	}
	cmd.Env = append(cmd.Env, variable+"="+part)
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
	for _, part := range []string{"lint", "test", "test-scripted", "test-necessity_test", "test-scripted,necessity_test", "test-steering-probe"} {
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
	want := strings.Fields("gate build kit judge-cases collection-legacy-kit-1.0 collection-legacy-kit-1.1 collection-state collection-kit collection-schemas collection-controls cases live-coverage promotion-tests migration-tests recording-tests engine-recording-schemas jcs-vectors ids-tests ratchet-prediction ratchet-prediction-file behaviour ids-cross-check outcomes engine-baselines corpus-schema-controls ratchet-audit-schema corpus-records export rule-growth")
	if !reflect.DeepEqual(all, want) {
		t.Fatalf("check inventory: got %v, want %v", all, want)
	}
	corpus := listedSteps(t, "check.sh", "CHECK_PART", "corpus", false)
	if !reflect.DeepEqual(corpus, []string{"build", "collection-state", "corpus-records"}) {
		t.Fatalf("corpus prerequisites: %v", corpus)
	}
	kits := listedSteps(t, "check.sh", "CHECK_PART", "kits", true)
	// Build and active-kit state are the only shared prerequisites.
	union := append([]string{"gate"}, kits...)
	for _, step := range corpus {
		if step != "build" && step != "collection-state" {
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
			out, err := exec.Command("bash", "../../"+tc.script, "--list-steps").CombinedOutput()
			exit, ok := err.(*exec.ExitError)
			if !ok || exit.ExitCode() != 2 || !strings.Contains(string(out), "unknown part 'unknown'") {
				t.Fatalf("got %v: %s", err, out)
			}
		})
	}
}
