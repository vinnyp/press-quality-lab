//go:build steering_probe

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

func config() LaunchConfig {
	return LaunchConfig{Executable: "/synthetic/claude", SubscriptionToken: "synthetic-token", MCPConfig: "synthetic.json", AllowedTools: "mcp__synthetic__*", MaxTurns: "3", MaxBudgetUSD: "0.25", Model: "synthetic-model"}
}
func TestLaunchContract(t *testing.T) {
	t.Setenv("ANTHROPIC_API_KEY", "inherited-synthetic")
	l, err := Prepare(config())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := l.Close(); err != nil {
			t.Error(err)
		}
	}()
	want := []string{"/synthetic/claude", "-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", "synthetic.json", "--tools", "", "--permission-mode", "dontAsk", "--allowedTools", "mcp__synthetic__*", "--setting-sources", "", "--max-turns", "3", "--max-budget-usd", "0.25", "--model", "synthetic-model"}
	if !reflect.DeepEqual(l.Cmd.Args, want) {
		t.Fatalf("args %q", l.Cmd.Args)
	}
	env := map[string]string{}
	for _, pair := range l.Cmd.Env {
		k, v, _ := strings.Cut(pair, "=")
		if _, ok := env[k]; ok {
			t.Fatal("duplicate environment")
		}
		env[k] = v
	}
	expected := map[string]string{"HOME": filepath.Join(l.root, "home"), "CLAUDE_CONFIG_DIR": filepath.Join(l.root, "config"), "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_OAUTH_TOKEN": "synthetic-token", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB": "1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "MCP_PROTOCOL_NEGOTIATION": "legacy", "DISABLE_AUTOUPDATER": "1", "DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
	if !reflect.DeepEqual(env, expected) {
		t.Fatalf("environment got %v want %v", env, expected)
	}
	if !l.Cmd.SysProcAttr.Setpgid {
		t.Fatal("missing process group")
	}
	for _, name := range []string{"home", "config", "work"} {
		entries, err := os.ReadDir(filepath.Join(l.root, name))
		if err != nil || len(entries) != 0 {
			t.Fatalf("not empty %s: %v", name, err)
		}
	}
	for _, key := range []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		if _, ok := env[key]; ok {
			t.Fatalf("subscription leaked %s", key)
		}
	}
	c := config()
	c.SubscriptionToken = ""
	c.APIKey = "synthetic-key"
	c.ExtraEnv = []string{"PROFILE=synthetic"}
	api, err := Prepare(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := api.Close(); err != nil {
			t.Error(err)
		}
	}()
	if !strings.Contains(strings.Join(api.Cmd.Env, "\n"), "ANTHROPIC_API_KEY=synthetic-key") {
		t.Fatal("missing explicit API credential")
	}
}
func TestInstructionAncestor(t *testing.T) {
	root := t.TempDir()
	work := filepath.Join(root, "work")
	if err := os.Mkdir(work, 0700); err != nil {
		t.Fatal(err)
	}
	if err := instructionFree(work); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"CLAUDE.md", "AGENTS.md", ".claude"} {
		t.Run(strings.ReplaceAll(name, ".", "_"), func(t *testing.T) {
			path := filepath.Join(root, name)
			if name == ".claude" {
				if err := os.Mkdir(path, 0700); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := os.WriteFile(path, []byte("synthetic"), 0600); err != nil {
					t.Fatal(err)
				}
			}
			if err := instructionFree(work); err == nil || !strings.Contains(err.Error(), "instruction ancestor contains "+name) {
				t.Fatalf("refusal %v", err)
			}
			if err := os.Remove(path); err != nil {
				t.Fatal(err)
			}
		})
	}
}
func TestApprovalLimits(t *testing.T) {
	for _, tc := range []struct {
		name, count, ceiling, cost, stop string
		calls                            int
	}{
		{"Count", "2", "10", "0.1", "trial_count", 2}, {"Ceiling", "5", "0.3", "0.1", "cost_ceiling", 3},
		{"MissingCount", "", "1", "0", "", 0}, {"InvalidCount", "1.5", "1", "0", "", 0}, {"ZeroCount", "0", "1", "0", "", 0}, {"MissingCeiling", "1", "", "0", "", 0}, {"InvalidCeiling", "1", "NaN", "0", "", 0}, {"ZeroCeiling", "1", "0", "0", "", 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			stop, err := RunApproved(func(k string) string {
				if k == "PQL_PROBE_TRIALS" {
					return tc.count
				}
				return tc.ceiling
			}, &out, []string{"alpha", "beta", "gamma", "delta", "epsilon"}, func(string) (string, error) {
				if !strings.Contains(out.String(), "planned trials:") || !strings.Contains(out.String(), "PQL_PROBE_CEILING_USD="+tc.ceiling) {
					t.Fatal("started before approval print")
				}
				calls++
				return tc.cost, nil
			})
			if calls != tc.calls || stop != tc.stop || (err != nil) != (tc.calls == 0) {
				t.Fatalf("calls=%d stop=%q err=%v", calls, stop, err)
			}
		})
	}
}
func TestSyntheticTrials(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "fake-claude")
	cmd := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "./testdata/fake.go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake: %v %s", err, out)
	}
	init := `{"type":"system","subtype":"init","session_id":"synthetic-session","model":"synthetic-model","tools":["synthetic"],"mcp_servers":[{"name":"synthetic","status":"connected"}],"future":{"kept":true}}` + "\n"
	for _, tc := range []struct {
		name, stream, after               string
		before, missing, invalid, timeout bool
	}{
		{"InitBefore", init + `{"type":"result","subtype":"success","num_turns":1,"total_cost_usd":0.01}`, "", true, false, false, false},
		{"InitAfter", init + `{"type":"result","subtype":"success"}`, "1", false, false, false, false},
		{"TurnLimit", init + `{"type":"result","subtype":"error_max_turns","is_error":true,"num_turns":3}`, "", true, false, false, false},
		{"BudgetLimit", init + `{"type":"result","subtype":"error_max_budget_usd","is_error":true,"total_cost_usd":0.25}`, "", true, false, false, false},
		{"Retry", init + `{"type":"system","subtype":"api_retry"}` + "\n" + `{"type":"result","subtype":"success"}`, "", true, false, false, false},
		{"MissingResult", init, "", true, true, false, false},
		{"NonJSON", init + "made up output\n" + `{"type":"result"}`, "", true, false, true, false},
		{"Parallel", init + `{"type":"assistant","message":{"model":"synthetic-model","content":[{"type":"tool_use","id":"second","name":"beta"},{"type":"tool_use","id":"first","name":"alpha"}],"usage":{"input_tokens":7}}}` + "\n" + `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"second","content":"made up"}]}}` + "\n" + `{"type":"result"}`, "", true, false, false, false},
		{"WallBound", init, "", true, true, false, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stream := filepath.Join(t.TempDir(), "stream.jsonl")
			if err := os.WriteFile(stream, []byte(tc.stream), 0600); err != nil {
				t.Fatal(err)
			}
			c := config()
			c.Executable = binary
			c.ExtraEnv = []string{"PROBE_STREAM=" + stream, "PROBE_AFTER_PROMPT=" + tc.after}
			if tc.timeout {
				c.ExtraEnv = append(c.ExtraEnv, "PROBE_HANG=1")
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
			wall := 10 * time.Second
			if tc.timeout {
				wall = 3 * time.Second
			}
			trial, err := Drive(l, "made up prompt", 2*time.Second, wall)
			if err != nil {
				t.Fatal(err)
			}
			if trial.InitBeforePrompt != tc.before || trial.MissingResult != tc.missing || (len(trial.InvalidLines) > 0) != tc.invalid || trial.TimedOut != tc.timeout {
				t.Fatalf("unexpected trial %+v", trial)
			}
			if trial.Events[0].SessionID != "synthetic-session" || string(trial.Events[0].Raw["future"]) != `{"kept":true}` || trial.Events[0].MCPServers[0].Status != "connected" {
				t.Fatal("lost init fields")
			}
			if tc.name == "Parallel" {
				m := trial.Events[1].Message
				if m.Model != "synthetic-model" || m.Content[0].ID != "second" || m.Content[1].ID != "first" || string(m.Usage) != `{"input_tokens":7}` || trial.Events[2].Message.Content[0].ToolUseID != "second" {
					t.Fatal("lost tool order or usage")
				}
			}
			if tc.name == "Retry" && trial.Events[1].Subtype != "api_retry" {
				t.Fatal("lost retry")
			}
			if tc.name == "TurnLimit" && (trial.Events[1].NumTurns != 3 || trial.Events[1].Subtype != "error_max_turns" || !trial.Events[1].IsError) {
				t.Fatal("lost turn count")
			}
			if tc.name == "BudgetLimit" && (trial.Events[1].TotalCostUSD.String() != "0.25" || trial.Events[1].Subtype != "error_max_budget_usd" || !trial.Events[1].IsError) {
				t.Fatal("lost budget")
			}
			if !strings.HasPrefix(trial.RawStream, tc.stream) {
				t.Fatal("lost raw stream")
			}
		})
	}
}
func TestReportEvidence(t *testing.T) {
	repository := t.TempDir()
	destination := t.TempDir()
	checks := []Check{{Name: "empty", Status: "passed"}, {Name: "observed", Status: "passed", Evidence: "synthetic evidence"}, {Name: "refused", Status: "failed", Evidence: "synthetic refusal"}}
	trial := Parse(strings.NewReader("not json\n"))
	if err := WriteReport(destination, repository, checks, trial); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join(destination, "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var report struct{ Checks []Check }
	if err := json.Unmarshal(data, &report); err != nil {
		t.Fatal(err)
	}
	if report.Checks[0].Status != "unknown" || report.Checks[1].Status != "passed" || report.Checks[2].Status != "failed" {
		t.Fatalf("checks %v", report.Checks)
	}
	raw, err := os.ReadFile(filepath.Join(destination, "stream.jsonl"))
	if err != nil || string(raw) != "not json\n" {
		t.Fatalf("raw %q %v", raw, err)
	}
	if err := WriteReport(repository, repository, checks, trial); err == nil || err.Error() != "report directory is inside repository" {
		t.Fatalf("refusal %v", err)
	}
	if entries, err := os.ReadDir(repository); err != nil || len(entries) != 0 {
		t.Fatal("refused report wrote files")
	}
}
