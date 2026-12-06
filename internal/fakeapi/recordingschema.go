package fakeapi

import (
	"os"
	"os/exec"
	"testing"
)

// ValidateRecordingSchema runs the repository's recording-set checker on dir
// when a Python with jsonschema is available, directly or through uv's
// offline cache, and skips the test otherwise. It adds no Go dependency.
func ValidateRecordingSchema(t testing.TB, script, dir string) {
	t.Helper()
	if python, err := exec.LookPath("python3"); err == nil {
		if exec.Command(python, "-I", "-B", "-c", "import jsonschema, referencing").Run() == nil {
			runRecordingSchema(t, exec.Command(python, "-I", "-B", script, dir))
			return
		}
	}
	if uv, err := exec.LookPath("uv"); err == nil {
		args := []string{"run", "--offline", "--with", "jsonschema==4.23.0", "python", "-I", "-B"}
		probe := exec.Command(uv, append(args, "-c", "import jsonschema, referencing")...)
		probe.Env = append(probe.Environ(), "PYTHONDONTWRITEBYTECODE=1")
		if probe.Run() == nil {
			cmd := exec.Command(uv, append(args, script, dir)...)
			cmd.Env = append(cmd.Environ(), "PYTHONDONTWRITEBYTECODE=1")
			runRecordingSchema(t, cmd)
			return
		}
	}
	if os.Getenv("PQL_REQUIRE_RECORDING_SCHEMA") == "1" {
		t.Fatal("schema validation required: no Python with jsonschema")
	}
	t.Skip("schema validation skipped: no Python with jsonschema, directly or in uv's offline cache")
}

func runRecordingSchema(t testing.TB, cmd *exec.Cmd) {
	t.Helper()
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("recording schema: %v %s", err, output)
	}
}
