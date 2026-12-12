//go:build steering_probe

package steeringprobe

import (
	"bytes"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestRunnerReportsAndLimits(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "fake-claude")
	cmd := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "./testdata/fake.go")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("build fake: %v %s", err, out)
	}
	stream := filepath.Join(t.TempDir(), "stream.jsonl")
	data := `{"type":"system","subtype":"init","session_id":"synthetic-session"}` + "\n" + `{"type":"assistant","message":{"model":"synthetic-model","content":[{"type":"tool_use","id":"call-one","name":"echo_result"}]}}` + "\n" + `{"type":"result","subtype":"error_max_budget_usd","total_cost_usd":0.25,"num_turns":2}` + "\n"
	if err := os.WriteFile(stream, []byte(data), 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name, count, ceiling, stop string
		calls                      int
	}{{"Count", "1", "1", "trial_count", 1}, {"Dollars", "3", "0.5", "cost_ceiling", 2}} {
		t.Run(row.name, func(t *testing.T) {
			output, repository := t.TempDir(), t.TempDir()
			count := 0
			var planText bytes.Buffer
			stop, err := RunTrials(func(key string) string {
				if key == "PQL_PROBE_TRIALS" {
					return row.count
				}
				if key == "PQL_PROBE_MAX_BUDGET_USD" {
					return "0.25"
				}
				return row.ceiling
			}, &planText, repository, output, "synthetic-model", []TrialPlan{{Name: "first", Prompt: "synthetic prompt"}, {Name: "second", Prompt: "synthetic prompt"}}, func(TrialPlan) (*Launch, func(Trial) []Check, func() error, error) {
				if !strings.Contains(planText.String(), "planned trials:") {
					t.Fatal("setup before printed plan")
				}
				count++
				c := config()
				c.Executable = binary
				c.ExtraEnv = []string{"PROBE_STREAM=" + stream}
				launch, err := Prepare(c)
				return launch, nil, func() error { return nil }, err
			})
			if err != nil || stop != row.stop || count != row.calls {
				t.Fatalf("stop=%s count=%d error=%v", stop, count, err)
			}
			entries, err := os.ReadDir(output)
			if err != nil {
				t.Fatal(err)
			}
			if len(entries) != row.calls {
				t.Fatalf("reports = %d", len(entries))
			}
			for _, entry := range entries {
				raw, err := os.ReadFile(filepath.Join(output, entry.Name(), "report.json"))
				if err != nil {
					t.Fatal(err)
				}
				var report struct {
					Checks []Check
					Trial  Trial
				}
				if err := json.Unmarshal(raw, &report); err != nil {
					t.Fatal(err)
				}
				if len(report.Trial.Events) != 3 || report.Trial.Events[0].SessionID != "synthetic-session" || report.Trial.Events[1].Message.Content[0].ID != "call-one" || report.Trial.Events[2].Subtype != "error_max_budget_usd" || report.Trial.Events[2].NumTurns != 2 || ReportedCost(report.Trial) != "0.25" {
					t.Fatalf("report %s", raw)
				}
				found := false
				for _, check := range report.Checks {
					if check.Name == "dollar_limit" && check.Status == "passed" && strings.Contains(check.Evidence, "cost_usd=0.25") {
						found = true
					}
				}
				if !found {
					t.Fatalf("missing ending evidence %s", raw)
				}
			}
		})
	}
}

func TestRunnerMasksCaptures(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "fake-claude")
	command := exec.Command("go", "build", "-tags=steering_probe", "-o", binary, "./testdata/fake.go")
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("fake build: %v %s", err, out)
	}
	stream := filepath.Join(t.TempDir(), "stream.jsonl")
	raw := `{"type":"system","subtype":"init"}` + "\n" + `{"type":"assistant","message":{"content":[{"type":"text","text":"synthetic-token"}]}}` + "\n" + `{"type":"result","total_cost_usd":0}`
	if err := os.WriteFile(stream, []byte(raw), 0600); err != nil {
		t.Fatal(err)
	}
	output := t.TempDir()
	_, err := RunTrials(func(key string) string {
		if key == "PQL_PROBE_TRIALS" {
			return "1"
		}
		return "1"
	}, &bytes.Buffer{}, t.TempDir(), output, "synthetic-model", []TrialPlan{{Name: "masked", Prompt: "synthetic"}}, func(TrialPlan) (*Launch, func(Trial) []Check, func() error, error) {
		c := config()
		c.Executable = binary
		c.ExtraEnv = []string{"PROBE_STREAM=" + stream}
		launch, err := Prepare(c)
		return launch, nil, func() error { return nil }, err
	})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(output)
	if err != nil || len(entries) != 1 {
		t.Fatalf("reports %v %v", entries, err)
	}
	for _, name := range []string{"report.json", "stream.jsonl"} {
		data, err := os.ReadFile(filepath.Join(output, entries[0].Name(), name))
		if err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(string(data), `"type"`) && !strings.Contains(string(data), `"Type"`) {
			t.Fatalf("capture lost stream fields: %s", data)
		}
		if strings.Contains(string(data), "synthetic-token") {
			t.Fatalf("unmasked credential in %s", name)
		}
	}
}
