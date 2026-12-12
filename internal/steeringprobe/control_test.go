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
	status := `{"mcpServers":[{"name":"probe","status":"connected","serverInfo":{"name":"probe","version":"1"},"tools":[{"name":"echo_result","annotations":{}}]}]}`
	usage := `{"toolSearch":{"enabled":false,"mode":"standard","reason":"not_registered"},"mcpTools":[{"name":"mcp__probe__echo_result","serverName":"probe","tokens":85,"isLoaded":false}]}`
	for _, row := range []struct {
		name, status, usage, session, tools string
		late, noRoute                       bool
	}{
		{"Connected", status, usage, "passed", "passed", false, false},
		{"Pending", strings.ReplaceAll(status, "connected", "pending"), usage, "failed", "unknown", false, false},
		{"Late", status, usage, "failed", "unknown", true, false},
		{"NoRoute", status, usage, "unknown", "passed", false, true},
		{"MissingStatus", "", usage, "failed", "unknown", false, false},
		{"MissingUsage", status, "", "passed", "unknown", false, false},
		{"ExtraStatusTool", strings.Replace(status, `"echo_result"`, `"other"`, 1), usage, "passed", "failed", false, false},
		{"SearchEnabled", status, strings.Replace(usage, `"enabled":false`, `"enabled":true`, 1), "passed", "failed", false, false},
		{"WrongContextTools", status, strings.Replace(usage, "mcp__probe__echo_result", "mcp__probe__other", 1), "passed", "failed", false, false},
		{"ErrorStatus", status, usage, "failed", "unknown", false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			trial := Trial{RouteMarker: "amber", PromptAt: time.Now().Add(time.Second)}
			if row.noRoute {
				trial.RouteMarker = ""
			}
			for i, payload := range []string{row.status, row.usage} {
				if payload != "" {
					trial.ControlResponses = append(trial.ControlResponses, controlFixture(fmt.Sprint(i), payload))
				}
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
			if got := fullToolsCheck(trial, []string{"echo_result"}); got.Status != row.tools {
				t.Fatalf("tools=%+v want %s", got, row.tools)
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
