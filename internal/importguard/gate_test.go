package importguard

import (
	"errors"
	"os"
	"os/exec"
	"strings"
	"testing"
)

func TestGateNecessityUnitTests(t *testing.T) {
	// KTD7: CI executes the test-only renderer's pure oracles, rather than only compiling evidence.
	b, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	source := string(b)
	start := strings.Index(source, "for tags in ")
	if start < 0 {
		t.Fatal("test variants loop missing")
	}
	end := strings.Index(source[start:], "\ndone")
	if end < 0 {
		t.Fatal("test variants loop not terminated")
	}
	// Evaluate only the job declarations with a recording step; never run the gate.
	script := "set -eu\nstep(){ printf '%s\\n' \"$*\"; }\n" + source[start:start+end+len("\ndone")]
	output, err := exec.Command("bash", "-c", script).CombinedOutput()
	if err != nil {
		t.Fatalf("declarations: %v %s", err, output)
	}
	for _, tags := range []string{"necessity_test", "scripted,necessity_test"} {
		want := "test-" + tags + " env GOFLAGS=-mod=readonly -tags=" + tags + " go test -count=1 -timeout=20m ./..."
		found := false
		for _, line := range strings.Split(string(output), "\n") {
			if line == want {
				found = true
			}
		}
		if !found {
			t.Fatalf("missing unit test job %q; declarations:\n%s", tags, output)
		}
	}
}

func TestGateDarwinAMD64(t *testing.T) {
	// QH9: the unsupported self-test architecture path must still build and vet.
	b, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	for _, command := range []string{"build", "vet"} {
		want := "step darwin-amd64-" + command + " env GOOS=darwin GOARCH=amd64 GOFLAGS=-mod=readonly go " + command + " ./..."
		found := false
		for _, line := range strings.Split(string(b), "\n") {
			found = found || line == want
		}
		if !found {
			t.Fatalf("missing job %q", want)
		}
	}
}

func TestGateClaudeCompatibilityDisabled(t *testing.T) {
	source, err := os.ReadFile("../../gate.sh")
	if err != nil {
		t.Fatal(err)
	}
	// Execute only the preamble. The first external command, timeout re-run,
	// and first step are all later than this environment boundary.
	boundary := strings.Index(string(source), "PINNED_GO=")
	if boundary < 0 {
		t.Fatal("gate preamble boundary missing")
	}
	script := string(source[:boundary]) + "\n[[ \"${PQL_CLAUDE_COMPAT+x}\" != x ]] || exit 91\n"
	command := exec.Command("bash", "-c", script)
	command.Env = []string{"PATH=/usr/bin:/bin", "PQL_CLAUDE_COMPAT=term"}
	if err := command.Run(); err != nil {
		t.Fatalf("gate did not clear compatibility opt in before work: %v", err)
	}
	// A readonly inherited shell variable cannot be cleared: refuse before work.
	readonly := exec.Command("bash", "-c", "readonly PQL_CLAUDE_COMPAT=term\n"+script)
	readonly.Env = []string{"PATH=/usr/bin:/bin"}
	output, err := readonly.CombinedOutput()
	var exit *exec.ExitError
	if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.Contains(string(output), "GATE ERROR: could not clear Claude compatibility opt in") {
		t.Fatalf("wrong gate refusal: %v %s", err, output)
	}
	clear := strings.Index(string(source), "unset PQL_CLAUDE_COMPAT")
	guard := strings.Index(string(source), `if [[ "${PQL_CLAUDE_COMPAT+x}" == x ]]`)
	rerun := strings.Index(string(source), "# ---- whole-script time limit")
	firstStep := strings.Index(string(source), "\nstep ")
	if clear < 0 || guard < clear || guard > boundary || clear > rerun || firstStep >= 0 && clear > firstStep {
		t.Fatal("compatibility clearing and refusal must precede gate work")
	}
}
