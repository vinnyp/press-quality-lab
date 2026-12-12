//go:build steering_probe

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"errors"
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
		name, count, ceiling, cap, cost, stop, wantErr string
		names, calls                                   int
		callbackError                                  bool
	}{
		{name: "Count", count: "2", ceiling: "0.5", cap: "0.25", cost: "0.1", stop: "trial_count", names: 5, calls: 2},
		{name: "Ceiling", count: "5", ceiling: "0.3", cap: "0.05", cost: "0.1", stop: "cost_ceiling", names: 5, calls: 3},
		{name: "OvershotCap", count: "2", ceiling: "0.5", cap: "0.25", cost: "0.3", stop: "cost_ceiling", names: 2, calls: 1},
		{name: "ExactBudget", count: "4", ceiling: "1.00", cap: "0.25", cost: "0.25", stop: "cost_ceiling", names: 4, calls: 4},
		{name: "ExcessBudget", count: "4", ceiling: "1.00", cap: "0.30", cost: "0.25", names: 4, wantErr: "planned trial budgets exceed PQL_PROBE_CEILING_USD"},
		{name: "ShortPlan", count: "10", ceiling: "1.0", cap: "0.5", cost: "0.1", stop: "plan_complete", names: 2, calls: 2},
		{name: "ExactCount", count: "2", ceiling: "1", cap: "0.25", cost: "0.1", stop: "trial_count", names: 2, calls: 2},
		{name: "MissingCost", count: "2", ceiling: "1", cap: "0.25", stop: "cost_unknown", names: 2, calls: 1, wantErr: "reported cost missing or invalid"},
		{name: "InvalidCost", count: "2", ceiling: "1", cap: "0.25", cost: "NaN", stop: "cost_unknown", names: 2, calls: 1, wantErr: "reported cost missing or invalid"},
		{name: "CallbackError", count: "2", ceiling: "1", cap: "0.25", stop: "trial_error", names: 2, calls: 1, callbackError: true, wantErr: "synthetic trial failure"},
		{name: "MissingCap", count: "2", ceiling: "1", names: 2, wantErr: "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"},
		{name: "ZeroCap", count: "2", ceiling: "1", cap: "0", names: 2, wantErr: "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"},
		{name: "NegativeCap", count: "2", ceiling: "1", cap: "-0.25", names: 2, wantErr: "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"},
		{name: "InvalidCap", count: "2", ceiling: "1", cap: "NaN", names: 2, wantErr: "PQL_PROBE_MAX_BUDGET_USD: positive decimal required"},
		{name: "MissingCount", ceiling: "1", cap: "0.25", names: 2, wantErr: "PQL_PROBE_TRIALS must be a positive integer"},
		{name: "InvalidCount", count: "1.5", ceiling: "1", cap: "0.25", names: 2, wantErr: "PQL_PROBE_TRIALS must be a positive integer"},
		{name: "ZeroCount", count: "0", ceiling: "1", cap: "0.25", names: 2, wantErr: "PQL_PROBE_TRIALS must be a positive integer"},
		{name: "MissingCeiling", count: "2", cap: "0.25", names: 2, wantErr: "PQL_PROBE_CEILING_USD: positive decimal required"},
		{name: "InvalidCeiling", count: "2", ceiling: "NaN", cap: "0.25", names: 2, wantErr: "PQL_PROBE_CEILING_USD: positive decimal required"},
		{name: "ZeroCeiling", count: "2", ceiling: "0", cap: "0.25", names: 2, wantErr: "PQL_PROBE_CEILING_USD: positive decimal required"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var out bytes.Buffer
			calls := 0
			names := []string{"alpha", "beta", "gamma", "delta", "epsilon"}[:tc.names]
			stop, err := RunApproved(func(k string) string {
				return map[string]string{"PQL_PROBE_TRIALS": tc.count, "PQL_PROBE_CEILING_USD": tc.ceiling, "PQL_PROBE_MAX_BUDGET_USD": tc.cap}[k]
			}, &out, names, func(name string) (string, error) {
				approval := "PQL_PROBE_TRIALS=" + tc.count + " PQL_PROBE_CEILING_USD=" + tc.ceiling + " PQL_PROBE_MAX_BUDGET_USD=" + tc.cap + "\n"
				if !strings.HasPrefix(out.String(), approval) || !strings.Contains(out.String(), "planned trials:") {
					t.Fatal("started before approval print with all three values")
				}
				if name != names[calls] {
					t.Fatalf("trial name %q want %q", name, names[calls])
				}
				calls++
				if tc.callbackError {
					return "", errors.New("synthetic trial failure")
				}
				return tc.cost, nil
			})
			gotErr := ""
			if err != nil {
				gotErr = err.Error()
			}
			if calls != tc.calls || stop != tc.stop || gotErr != tc.wantErr {
				t.Fatalf("calls=%d stop=%q err=%q; want calls=%d stop=%q err=%q", calls, stop, gotErr, tc.calls, tc.stop, tc.wantErr)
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

func TestPrepareRefusals(t *testing.T) {
	parent := t.TempDir()
	base := config()
	base.ParentDirectory = parent
	launch, err := Prepare(base)
	if err != nil {
		t.Fatal(err)
	}
	if err := launch.Close(); err != nil {
		t.Fatal(err)
	}
	rows := []struct {
		name, want string
		change     func(*LaunchConfig)
	}{
		{"NeitherCredential", "exactly one credential required", func(c *LaunchConfig) { c.SubscriptionToken = "" }},
		{"BothCredentials", "exactly one credential required", func(c *LaunchConfig) { c.APIKey = "synthetic-key" }},
		{"RelativeExecutable", "absolute executable required", func(c *LaunchConfig) { c.Executable = "claude" }},
	}
	for _, pair := range []string{"BROKEN", "=value", "PROFILE=value\x00"} {
		rows = append(rows, struct {
			name, want string
			change     func(*LaunchConfig)
		}{strings.ReplaceAll(pair, "\x00", "NUL"), "invalid extra environment pair", func(c *LaunchConfig) { c.ExtraEnv = []string{pair} }})
	}
	for _, key := range []string{"HOME", "PATH", "CLAUDE_CONFIG_DIR", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"} {
		rows = append(rows, struct {
			name, want string
			change     func(*LaunchConfig)
		}{key, "reserved environment key " + key, func(c *LaunchConfig) { c.ExtraEnv = []string{key + "=synthetic"} }})
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			c := base
			row.change(&c)
			launch, err := Prepare(c)
			if launch != nil {
				defer func() {
					if err := launch.Close(); err != nil {
						t.Error(err)
					}
				}()
			}
			if err == nil || err.Error() != row.want || launch != nil {
				t.Errorf("launch=%v error=%v; want %q", launch, err, row.want)
			}
			entries, err := os.ReadDir(parent)
			if err != nil || len(entries) != 0 {
				t.Fatalf("temporary directories left behind: %v %v", entries, err)
			}
		})
	}
}

func TestAPIKeyExcludesOAuth(t *testing.T) {
	c := config()
	c.SubscriptionToken = ""
	c.APIKey = "synthetic-key"
	launch, err := Prepare(c)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := launch.Close(); err != nil {
			t.Error(err)
		}
	}()
	env := map[string]string{}
	for _, pair := range launch.Cmd.Env {
		key, value, _ := strings.Cut(pair, "=")
		env[key] = value
	}
	if env["ANTHROPIC_API_KEY"] != "synthetic-key" {
		t.Fatal("missing explicit API credential")
	}
	if _, ok := env["CLAUDE_CODE_OAUTH_TOKEN"]; ok {
		t.Fatal("API-key launch contains OAuth token variable")
	}
}

func TestReportContainment(t *testing.T) {
	parent := t.TempDir()
	repository := filepath.Join(parent, "repo")
	inside := filepath.Join(repository, "inside")
	sibling := filepath.Join(parent, "repo-out")
	for _, dir := range []string{repository, inside, sibling} {
		if err := os.Mkdir(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(inside, alias); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct{ name, dir, status, want string }{
		{"SiblingPrefix", sibling, "passed", ""},
		{"Inside", inside, "passed", "report directory is inside repository"},
		{"SymlinkIntoRepository", alias, "passed", "report directory is inside repository"},
		{"InvalidStatus", sibling, "invalid", "invalid check status"},
	} {
		t.Run(row.name, func(t *testing.T) {
			// Each row gets an empty destination, including the accepted sibling control.
			for _, name := range []string{"report.json", "stream.jsonl"} {
				path := filepath.Join(sibling, name)
				if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
					t.Fatal(err)
				}
			}
			err := WriteReport(row.dir, repository, []Check{{Name: "observed", Status: row.status, Evidence: "synthetic evidence"}}, Trial{RawStream: "synthetic stream"})
			if row.want == "" {
				if err != nil {
					t.Fatal(err)
				}
				for _, name := range []string{"report.json", "stream.jsonl"} {
					if _, err := os.Stat(filepath.Join(row.dir, name)); err != nil {
						t.Fatal(err)
					}
				}
			} else {
				if err == nil || err.Error() != row.want {
					t.Errorf("error=%v; want %q", err, row.want)
				}
				entries, err := os.ReadDir(row.dir)
				if err != nil || len(entries) != 0 {
					t.Fatalf("refused report wrote files: %v %v", entries, err)
				}
			}
		})
	}
}
