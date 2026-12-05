package main

// A copy of fakeapi.ValidateRecordingSchema: package main's own tests may not
// import fakeapi, whose net/http use TestDependencyMatrix forbids here.
import (
	"os"
	"os/exec"
	"testing"
)

// validateRecordingSchema runs the repository's recording-set checker on dir
// when a Python with jsonschema is available, directly or through uv's
// offline cache, and skips the test otherwise. It adds no Go dependency.
func validateRecordingSchema(t testing.TB, script, dir string) {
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

func TestRecordingSchemaUnavailableSkips(t *testing.T) {
	t.Setenv("PQL_REQUIRE_RECORDING_SCHEMA", "0")
	t.Setenv("PATH", t.TempDir())
	skipped := false
	t.Run("unavailable", func(t *testing.T) {
		t.Cleanup(func() { skipped = t.Skipped() })
		validateRecordingSchema(t, "unused", "unused")
	})
	if !skipped {
		t.Fatal("unavailable schema checker reported a pass")
	}
}

type requiredSchemaSpy struct {
	testing.TB
	failed bool
}

func (s *requiredSchemaSpy) Fatal(...any) { s.failed = true; panic("schema unavailable") }
func (s *requiredSchemaSpy) Skip(...any)  { panic("schema skipped") }

func TestRecordingSchemaRequiredFails(t *testing.T) {
	t.Setenv("PATH", t.TempDir())
	t.Setenv("PQL_REQUIRE_RECORDING_SCHEMA", "1")
	spy := &requiredSchemaSpy{TB: t}
	defer func() {
		recovered := recover()
		if recovered == nil || !spy.failed {
			t.Error("required unavailable schema checker did not fail")
		}
	}()
	validateRecordingSchema(spy, "unused", "unused")
}
