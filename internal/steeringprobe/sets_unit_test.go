//go:build steering_probe && !scripted

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"net"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestReadProbeEnvironment(t *testing.T) {
	base := map[string]string{
		"PQL_PROBE_CLAUDE": "/synthetic/claude",
		"PQL_PROBE_OUTPUT": "/synthetic/output", "PQL_PROBE_MODEL": "synthetic-model",
		"PQL_PROBE_PROMPT": "synthetic prompt", "PQL_PROBE_MAX_TURNS": "3",
		"PQL_PROBE_MAX_BUDGET_USD": "0.25", "PQL_PROBE_SET": "synthetic",
		"PQL_PROBE_SUBSCRIPTION_TOKEN": "synthetic-token",
		"PQL_PROBE_STEERING":           "{}", "PQL_PROBE_TOOLS": `["echo_result"]`,
		"PQL_PROBE_SUBJECT": "/synthetic/subject.json",
	}
	rows := []struct {
		name, key, value, want string
		readOnly               bool
	}{
		{"Synthetic", "", "", "", false},
		{"ReadOnlySubscription", "", "", "", true},
		{"Executable", "PQL_PROBE_CLAUDE", "claude", "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and PQL_PROBE_PROMPT required", false},
		{"Output", "PQL_PROBE_OUTPUT", "output", "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and PQL_PROBE_PROMPT required", false},
		{"Model", "PQL_PROBE_MODEL", "", "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and PQL_PROBE_PROMPT required", false},
		{"Prompt", "PQL_PROBE_PROMPT", "", "absolute PQL_PROBE_CLAUDE and PQL_PROBE_OUTPUT, PQL_PROBE_MODEL and PQL_PROBE_PROMPT required", false},
		{"MalformedTurns", "PQL_PROBE_MAX_TURNS", "three", "positive PQL_PROBE_MAX_TURNS required", false},
		{"ZeroTurns", "PQL_PROBE_MAX_TURNS", "0", "positive PQL_PROBE_MAX_TURNS required", false},
		{"NegativeTurns", "PQL_PROBE_MAX_TURNS", "-1", "positive PQL_PROBE_MAX_TURNS required", false},
		{"MissingTurns", "PQL_PROBE_MAX_TURNS", "", "positive PQL_PROBE_MAX_TURNS required", false},
		{"MalformedBudget", "PQL_PROBE_MAX_BUDGET_USD", "NaN", "PQL_PROBE_MAX_BUDGET_USD: positive decimal required", false},
		{"ZeroBudget", "PQL_PROBE_MAX_BUDGET_USD", "0", "PQL_PROBE_MAX_BUDGET_USD: positive decimal required", false},
		{"NegativeBudget", "PQL_PROBE_MAX_BUDGET_USD", "-0.25", "PQL_PROBE_MAX_BUDGET_USD: positive decimal required", false},
		{"MissingBudget", "PQL_PROBE_MAX_BUDGET_USD", "", "PQL_PROBE_MAX_BUDGET_USD: positive decimal required", false},
		{"Set", "PQL_PROBE_SET", "other", "PQL_PROBE_SET must be synthetic or read-only", false},
		{"MissingSyntheticToken", "PQL_PROBE_SUBSCRIPTION_TOKEN", "", "PQL_PROBE_SUBSCRIPTION_TOKEN required", false},
		{"MissingReadOnlyToken", "PQL_PROBE_SUBSCRIPTION_TOKEN", "", "PQL_PROBE_SUBSCRIPTION_TOKEN required", true},
		{"APIKeyOnly", "PQL_PROBE_SUBSCRIPTION_TOKEN", "", "PQL_PROBE_SUBSCRIPTION_TOKEN required", false},
		{"Steering", "PQL_PROBE_STEERING", "{", "PQL_PROBE_STEERING must hold the steering form configuration", false},
		{"Subject", "PQL_PROBE_SUBJECT", "subject.json", "absolute PQL_PROBE_SUBJECT required", true},
		{"MalformedTools", "PQL_PROBE_TOOLS", "[", "PQL_PROBE_TOOLS: unexpected end of JSON input", false},
		{"WrongToolsType", "PQL_PROBE_TOOLS", "{}", "PQL_PROBE_TOOLS: json: cannot unmarshal object into Go value of type []string", false},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			values := map[string]string{}
			for k, v := range base {
				values[k] = v
			}
			if row.readOnly {
				values["PQL_PROBE_SET"] = "read-only"
			}
			if row.key != "" {
				values[row.key] = row.value
			}
			if row.name == "APIKeyOnly" {
				values["PQL_PROBE_API_KEY"] = "synthetic-key"
			}
			got, err := readProbeEnvironment(func(k string) string { return values[k] })
			if row.want != "" {
				if err == nil || err.Error() != row.want {
					t.Fatalf("error=%v; want %q", err, row.want)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			want := probeEnvironment{
				launch: LaunchConfig{Executable: "/synthetic/claude", Model: "synthetic-model", MaxTurns: "3", MaxBudgetUSD: "0.25"},
				set:    "synthetic", output: "/synthetic/output", prompt: "synthetic prompt", steering: "{}", subject: "/synthetic/subject.json",
				subscription: "synthetic-token", tools: []string{"echo_result"},
			}
			if row.readOnly {
				want.set = "read-only"
			}
			if !reflect.DeepEqual(got, want) {
				t.Fatalf("environment=%+v; want %+v", got, want)
			}
		})
	}
}

func TestGatewayChecksOffline(t *testing.T) {
	root := t.TempDir()
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	workspace, err := throwaway.BeginAt(filepath.Join(root, "workspace"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	})
	copy, err := workspace.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := workspace.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, fixture, false)
	t.Cleanup(api.Close)
	env, err := unconfined.Environment(unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", BaseURL: api.URL + "/api", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": fixture.Credential.Key}})
	if err != nil {
		t.Fatal(err)
	}
	server, err := gateway.StartServer(mcp.Options{Workspace: workspace, Copy: copy, Args: []string{"mcp"}, Environment: env, Launcher: unconfined.Launcher{}, Revision: "2025-11-25", Budget: probeBudget}, probeServerConfig(livemask.New(nil, nil), map[string]int{"echo_result": 1}))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	listener, err := gateway.Listen("", gateway.Config{Token: "synthetic-offline", FrameBytes: 1 << 20, AcceptTimeout: time.Second, HelloTimeout: time.Second})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	})
	var listed []struct{ Name string }
	if err := json.Unmarshal(server.CanonicalTools(), &listed); err != nil {
		t.Fatal(err)
	}
	tools := []string{}
	for _, tool := range listed {
		tools = append(tools, "mcp__"+serverName+"__"+tool.Name)
	}
	if len(tools) < 2 {
		t.Fatalf("fixture tools=%v", tools)
	}
	client, peer := net.Pipe()
	if err := client.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- server.Serve("offline", peer) }()
	t.Cleanup(func() {
		if err := client.Close(); err != nil {
			t.Error(err)
		}
		if err := <-done; err != nil {
			t.Error(err)
		}
		if err := peer.Close(); err != nil {
			t.Error(err)
		}
	})
	for i, name := range []string{"echo_result", "write_item"} {
		request := fmt.Sprintf(`{"jsonrpc":"2.0","id":%d,"method":"tools/call","params":{"name":%q,"arguments":{}}}`, i+1, name)
		if err := gatewaywire.WriteFrame(client, []byte(request), 1<<20); err != nil {
			t.Fatal(err)
		}
		if _, err := gatewaywire.ReadFrame(client, 1<<20); err != nil {
			t.Fatal(err)
		}
	}
	journal := server.CallJournal()
	if len(journal) != 2 || journal[0].Outcome != "forwarded" || journal[1].Outcome != "refused_outside_forwarded_set" {
		t.Fatalf("journal=%+v", journal)
	}
	for _, row := range []struct {
		name, status, deferred, resultTool, full, forwarded, refused string
		missing                                                      bool
	}{
		{"Connected", "connected", "[]", "", "passed", "unknown", "unknown", false},
		{"NotConnected", "disconnected", "[]", "", "unknown", "unknown", "unknown", false},
		{"MissingTool", "connected", "[]", "", "failed", "unknown", "unknown", true},
		{"DeferredTools", "connected", `["echo_result"]`, "", "failed", "unknown", "unknown", false},
		{"ForwardedCall", "connected", "[]", "echo_result", "passed", "passed", "unknown", false},
		{"RefusedCall", "connected", "[]", "write_item", "passed", "unknown", "passed", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			names := tools
			if row.missing {
				names = tools[1:]
			}
			bare := []map[string]string{}
			prefixed := []map[string]any{}
			for _, name := range names {
				bare = append(bare, map[string]string{"name": strings.TrimPrefix(name, "mcp__service__")})
				prefixed = append(prefixed, map[string]any{"name": name, "serverName": probeServerName, "tokens": 85, "isLoaded": false})
			}
			status, err := json.Marshal(map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": row.status, "tools": bare}}})
			if err != nil {
				t.Fatal(err)
			}
			usage, err := json.Marshal(map[string]any{"categories": []any{map[string]any{"name": "MCP tools", "tokens": 85 * len(names)}}, "toolSearch": map[string]any{"enabled": row.name == "DeferredTools", "mode": "standard", "reason": "not_registered"}, "mcpTools": prefixed})
			if err != nil {
				t.Fatal(err)
			}
			trial := Trial{RouteMarker: "offline", PromptAt: time.Now().Add(time.Second), ControlResponses: []ControlResponse{controlFixture("pql-offline-status", string(status)), controlFixture("pql-offline-usage", string(usage))}}

			if row.resultTool != "" {
				trial.Events = append(trial.Events, Event{Message: Message{Content: []Block{{Type: "tool_use", ID: "call", Name: "mcp__" + serverName + "__" + row.resultTool}, {Type: "tool_result", ToolUseID: "call"}}}})
			}
			checks := gatewayChecks(trial, server, listener)
			want := []string{row.full, row.forwarded, row.refused}
			wantNames := []string{"gateway_full_tools_no_deferred", "forwarded_call_returned", "refused_call_returned"}
			if len(checks) != 3 {
				t.Fatalf("checks=%+v", checks)
			}
			for i, check := range checks {
				if check.Name != wantNames[i] || check.Status != want[i] {
					t.Fatalf("check=%+v; want %s=%s", check, wantNames[i], want[i])
				}
				if (check.Evidence == "") != (want[i] == "unknown") {
					t.Fatalf("unexpected evidence: %+v", check)
				}
			}
		})
	}
}
