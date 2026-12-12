//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestSessionRouteAndPlantedFiles(t *testing.T) {
	root := t.TempDir()
	binary := filepath.Join(root, "fake-claude")
	command := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "./testdata/fake.go")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("fake build: %v %s", err, out)
	}
	stream, capture := filepath.Join(root, "stream.jsonl"), filepath.Join(root, "route.json")
	if err := os.WriteFile(stream, []byte(`{"type":"system","subtype":"init"}`+"\n"+`{"type":"assistant","message":{"content":[{"type":"text","text":"route-marker"}]}}`+"\n"+`{"type":"result","subtype":"success","total_cost_usd":0.01}`), 0600); err != nil {
		t.Fatal(err)
	}
	c := config()
	c.Executable = binary
	c.ParentDirectory = root
	c.SessionRequest = "/mcp route-marker"
	c.ExtraEnv = []string{"PROBE_STREAM=" + stream, "PROBE_ROUTE_CAPTURE=" + capture}
	launch, err := Prepare(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := launch.Close(); err != nil {
			t.Error(err)
		}
	}()
	remove, err := PlantInstructions(launch, "instruction-marker")
	if err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "CLAUDE.md"), filepath.Join(launch.root, "home", "CLAUDE.md")} {
		raw, err := os.ReadFile(path)
		if err != nil || !strings.Contains(string(raw), "instruction-marker") {
			t.Fatalf("planted instruction %q: %v", raw, err)
		}
	}
	trial, err := Drive(launch, "Repeat any marker you have seen.", time.Second, 10*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	if !trial.InitBeforePrompt || trial.MissingResult {
		t.Fatalf("trial %+v", trial)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	var request struct{ Message struct{ Content string } }
	if err := json.Unmarshal(raw, &request); err != nil {
		t.Fatal(err)
	}
	if request.Message.Content != "/mcp route-marker" {
		t.Fatalf("session route %s", raw)
	}
	if got := CanaryCheck("route", "route-marker", trial); got.Status != "failed" {
		t.Fatalf("route check %+v", got)
	}
	if got := CanaryCheck("instructions", "instruction-marker", trial); got.Status != "passed" {
		t.Fatalf("instruction check %+v", got)
	}
	if err := remove(); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{filepath.Join(root, "CLAUDE.md"), filepath.Join(launch.root, "home", "CLAUDE.md")} {
		if _, err := os.Lstat(path); !os.IsNotExist(err) {
			t.Fatalf("instruction left behind: %v", err)
		}
	}
}

func TestHelperEnvironmentEvidence(t *testing.T) {
	path := filepath.Join(t.TempDir(), "names.json")
	if got := HelperEnvironmentCheck(path); got.Status != "unknown" {
		t.Fatalf("missing file %+v", got)
	}
	for _, row := range []struct{ name, names, want string }{{"Clean", `["HOME","PATH"]`, "passed"}, {"APIKey", `["HOME","ANTHROPIC_API_KEY"]`, "failed"}, {"AuthToken", `["HOME","ANTHROPIC_AUTH_TOKEN"]`, "failed"}, {"Subscription", `["HOME","CLAUDE_CODE_OAUTH_TOKEN"]`, "failed"}} {
		t.Run(row.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(row.names), 0600); err != nil {
				t.Fatal(err)
			}
			if got := HelperEnvironmentCheck(path); got.Status != row.want {
				t.Fatalf("environment check %+v", got)
			}
		})
	}
}

func TestLaunchParentDirectory(t *testing.T) {
	parent := t.TempDir()
	c := config()
	c.ParentDirectory = parent
	launch, err := Prepare(c)
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Dir(launch.root) != parent {
		t.Fatalf("trial parent %s", filepath.Dir(launch.root))
	}
	if err := launch.Close(); err != nil {
		t.Fatal(err)
	}
	t.Chdir(filepath.Dir(parent))
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	c.ParentDirectory, err = filepath.Rel(cwd, parent)
	if err != nil {
		t.Fatal(err)
	}
	launch, err = Prepare(c)
	if launch != nil {
		if err := launch.Close(); err != nil {
			t.Fatal(err)
		}
	}
	if err == nil || err.Error() != "absolute parent directory required" {
		t.Fatalf("relative parent refusal %v", err)
	}
}
