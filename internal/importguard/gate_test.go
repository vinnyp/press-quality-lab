package importguard

import (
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
