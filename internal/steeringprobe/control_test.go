//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func controlFixture(id, payload string) ControlResponse {
	return ControlResponse{Raw: json.RawMessage(fmt.Sprintf(`{"type":"control_response","response":{"subtype":"success","request_id":%q,"response":%s}}`, id, payload)), At: time.Now()}
}

func TestControlObservations(t *testing.T) {
	status := `{"mcpServers":[{"name":"service","status":"connected","serverInfo":{"name":"service","version":"1"},"tools":[{"name":"echo_result","annotations":{}}]}]}`
	usage := `{"categories":[{"name":"MCP tools","tokens":90}],"toolSearch":{"enabled":false,"mode":"standard","reason":"not_registered"},"mcpTools":[{"name":"mcp__service__echo_result","serverName":"service","tokens":85,"isLoaded":false}]}`
	for _, row := range []struct {
		name, status, usage, session, tools string
		late, noRoute                       bool
	}{
		{"Connected", status, usage, "passed", "passed", false, false},
		{"Pending", strings.ReplaceAll(status, "connected", "pending"), usage, "failed", "unknown", false, false},
		{"Late", status, usage, "failed", "unknown", true, false},
		{"NoRoute", status, usage, "unknown", "unknown", false, true},
		{"MissingStatus", "", usage, "failed", "unknown", false, false},
		{"MissingUsage", status, "", "passed", "unknown", false, false},
		{"ExtraStatusTool", strings.Replace(status, `"echo_result"`, `"other"`, 1), usage, "passed", "failed", false, false},
		{"SearchEnabled", status, strings.Replace(usage, `"enabled":false`, `"enabled":true`, 1), "passed", "failed", false, false},
		{"WrongContextTools", status, strings.Replace(usage, "mcp__service__echo_result", "mcp__service__other", 1), "passed", "failed", false, false},
		{"ErrorStatus", status, usage, "failed", "unknown", false, false},
		{"LoadedLater", status, strings.Replace(usage, `"isLoaded":false`, `"isLoaded":true`, 1), "passed", "passed", false, false},
		{"CategoryBelowHalf", status, strings.Replace(usage, `"tokens":90`, `"tokens":42`, 1), "passed", "failed", false, false},
		{"CategoryZero", status, strings.ReplaceAll(strings.Replace(usage, `"tokens":90`, `"tokens":0`, 1), `"tokens":85`, `"tokens":0`), "passed", "failed", false, false},
		{"CategoryMissing", status, strings.Replace(usage, `"categories":[{"name":"MCP tools","tokens":90}],`, "", 1), "passed", "unknown", false, false},
		{"ToolTokensMissing", status, strings.Replace(usage, `"tokens":85,`, "", 1), "passed", "unknown", false, false},
		{"EmptyCanonical", strings.Replace(status, `[{"name":"echo_result","annotations":{}}]`, "[]", 1), strings.Replace(usage, `[{"name":"mcp__service__echo_result","serverName":"service","tokens":85,"isLoaded":false}]`, "[]", 1), "passed", "unknown", false, false},
		{"ForeignStatus", status, usage, "failed", "unknown", false, false},
		{"ForeignUsage", status, usage, "passed", "unknown", false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			trial := Trial{RouteMarker: "amber", PromptAt: time.Now().Add(time.Second)}
			if row.noRoute {
				trial.RouteMarker = ""
			}
			for i, payload := range []string{row.status, row.usage} {
				if payload != "" {
					trial.ControlResponses = append(trial.ControlResponses, controlFixture(fmt.Sprintf("pql-amber-%d", i), payload))
				}
			}
			if row.name == "ForeignStatus" || row.name == "ForeignUsage" {
				i := 0
				if row.name == "ForeignUsage" {
					i = 1
				}
				trial.ControlResponses[i].Raw = json.RawMessage(strings.Replace(string(trial.ControlResponses[i].Raw), "pql-amber-", "pql-foreign-", 1))
			}
			if row.name == "ErrorStatus" {
				trial.ControlResponses[0].Raw = json.RawMessage(`{"type":"control_response","response":{"subtype":"error","request_id":"0","error":"not ready"}}`)
			}
			if row.late {
				trial.PromptAt = time.Now().Add(-time.Second)
			}
			if got := sessionCheck(trial); got.Status != row.session {
				t.Fatalf("session=%+v want %s", got, row.session)
			}
			canonical := []string{"echo_result"}
			if row.name == "EmptyCanonical" {
				canonical = nil
			}
			if got := fullToolsCheck(trial, canonical); got.Status != row.tools {
				t.Fatalf("tools=%+v want %s", got, row.tools)
			} else if row.name == "Connected" {
				for _, evidence := range []string{"category_tokens=90", "summed_tokens=85", "isLoaded_true=0", "isLoaded_false=1"} {
					if !strings.Contains(got.Evidence, evidence) {
						t.Fatalf("missing %s in %s", evidence, got.Evidence)
					}
				}
			}
		})
	}
}

func TestControlTokenSum(t *testing.T) {
	status := `{"mcpServers":[{"name":"service","status":"connected","tools":[{"name":"first"},{"name":"second"}]}]}`
	for _, row := range []struct {
		name     string
		category int
		want     string
	}{
		{"EqualSum", 86, "passed"}, {"ExactlyHalf", 43, "passed"}, {"BelowHalf", 42, "failed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			usage := fmt.Sprintf(`{"categories":[{"name":"MCP tools","tokens":%d}],"toolSearch":{"enabled":false},"mcpTools":[{"name":"mcp__service__first","serverName":"service","tokens":40,"isLoaded":true},{"name":"mcp__service__second","serverName":"service","tokens":46,"isLoaded":false},{"name":"mcp__other__third","serverName":"other","tokens":100,"isLoaded":true}]}`, row.category)
			trial := Trial{RouteMarker: "sum", PromptAt: time.Now().Add(time.Second), ControlResponses: []ControlResponse{controlFixture("pql-sum-1", status), controlFixture("pql-sum-2", usage)}}
			got := fullToolsCheck(trial, []string{"first", "second"})
			if got.Status != row.want {
				t.Fatalf("tools=%+v want %s", got, row.want)
			}
			for _, evidence := range []string{"summed_tokens=86", "isLoaded_true=1", "isLoaded_false=1"} {
				if !strings.Contains(got.Evidence, evidence) {
					t.Fatalf("missing %s in %s", evidence, got.Evidence)
				}
			}
		})
	}
}

func TestSyntheticModelSkipped(t *testing.T) {
	for _, row := range []struct{ output, want string }{
		{`{"type":"assistant","message":{"model":"<synthetic>"}}` + "\n" + `{"type":"assistant","message":{"model":"real"}}`, "passed"},
		{`{"type":"assistant","message":{"model":"<synthetic>"}}`, "unknown"},
	} {
		for _, check := range Observe(Parse(strings.NewReader(row.output)), "real") {
			if check.Name == "served_model" && (check.Status != row.want || row.want == "passed" && !strings.Contains(check.Evidence, "skipped <synthetic>=1")) {
				t.Fatalf("model=%+v", check)
			}
		}
	}
}

func TestControlCaptureMask(t *testing.T) {
	trial := Parse(strings.NewReader(string(controlFixture("id", `{"credential":"synthetic-secret"}`).Raw)))
	if len(trial.ControlResponses) != 1 || !strings.Contains(string(trial.ControlResponses[0].Raw), "synthetic-secret") {
		t.Fatal("control not captured")
	}
	masker := livemask.New(nil, nil)
	masker.AddCredentials([]livemask.Credential{{Value: "synthetic-secret", Secret: true}})
	if err := maskCapture(reflect.ValueOf(&trial).Elem(), masker.Live); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(trial.ControlResponses[0].Raw), "synthetic-secret") {
		t.Fatal("control credential not masked")
	}
}

func TestToolSearchReserved(t *testing.T) {
	c := config()
	c.ExtraEnv = []string{"ENABLE_TOOL_SEARCH=true"}
	l, err := Prepare(c)
	if l != nil {
		if e := l.Close(); e != nil {
			t.Fatal(e)
		}
	}
	if err == nil || err.Error() != "reserved environment key ENABLE_TOOL_SEARCH" {
		t.Fatalf("override=%v", err)
	}
}

func TestControlPendingWithholdsPrompt(t *testing.T) {
	testPendingRoute(t, false)
}
func TestControlExitPendingWithholdsPrompt(t *testing.T) {
	testPendingRoute(t, true)
}
func testPendingRoute(t *testing.T, exit bool) {
	t.Helper()
	root := t.TempDir()
	binary := filepath.Join(root, "fake")
	if out, err := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "./testdata/fake.go").CombinedOutput(); err != nil {
		t.Fatalf("build: %v %s", err, out)
	}
	stream, capture := filepath.Join(root, "stream"), filepath.Join(root, "requests")
	if err := os.WriteFile(stream, []byte(`{"type":"result"}`), 0600); err != nil {
		t.Fatal(err)
	}
	c := config()
	c.Executable = binary
	c.ParentDirectory = root
	c.RouteMarker = "pending-marker"
	c.ExtraEnv = []string{"PROBE_STREAM=" + stream, "PROBE_ROUTE_CAPTURE=" + capture, "PROBE_PENDING=1"}
	if exit {
		c.ExtraEnv = append(c.ExtraEnv, "PROBE_EXIT_PENDING=1")
	}
	l, err := Prepare(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	}()
	trial, driveErr := Drive(l, "must not send", 600*time.Millisecond, 5*time.Second)
	raw, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if !trial.RouteStopped || !trial.PromptAt.IsZero() || len(trial.ControlResponses) < 2 || strings.Contains(string(raw), `"type":"user"`) {
		t.Fatalf("prompt sent or stop not recorded: %+v requests=%s", trial, raw)
	}
	if driveErr != nil {
		t.Fatal(driveErr)
	}
}
