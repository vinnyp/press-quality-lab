//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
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
	c.RouteMarker = "route-marker"
	c.ExtraEnv = []string{"PROBE_STREAM=" + stream, "PROBE_ROUTE_CAPTURE=" + capture, "PROBE_UNRELATED=1"}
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
	if trial.PromptAt.IsZero() || trial.MissingResult || len(trial.ControlResponses) != 5 {
		t.Fatalf("trial %+v", trial)
	}
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 5 {
		t.Fatalf("requests=%s", raw)
	}
	for i, subtype := range []string{"initialize", "mcp_status", "mcp_status", "get_context_usage"} {
		var wire struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		if err := json.Unmarshal([]byte(lines[i]), &wire); err != nil {
			t.Fatal(err)
		}
		if wire.Type != "control_request" || wire.RequestID != fmt.Sprintf("pql-route-marker-%d", i+1) || wire.Request.Subtype != subtype {
			t.Fatalf("request %d=%s", i, lines[i])
		}
	}
	if !strings.Contains(lines[4], `"type":"user"`) {
		t.Fatalf("prompt=%s", lines[4])
	}
	if trial.ControlResponses[3].At.Sub(trial.ControlResponses[2].At) < 250*time.Millisecond {
		t.Fatal("did not wait through pending")
	}
	if got := sessionCheck(trial); got.Status != "passed" {
		t.Fatalf("session=%+v", got)
	}
	if got := fullToolsCheck(trial, []string{"echo_result"}); got.Status != "passed" {
		t.Fatalf("tools=%+v", got)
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
