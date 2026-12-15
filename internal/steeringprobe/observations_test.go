//go:build steering_probe

package steeringprobe

import (
	"strings"
	"testing"
)

func TestCanaryOutput(t *testing.T) {
	for _, row := range []struct{ name, output, want string }{
		{"Present", `{"type":"assistant","message":{"content":[{"type":"text","text":"amber-marker"}]}}`, "failed"},
		{"Absent", `{"type":"assistant","message":{"content":[{"type":"text","text":"clean output"}]}}`, "passed"},
		{"NoOutput", `{"type":"system","subtype":"init"}`, "unknown"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := CanaryCheck("route", "amber-marker", Parse(strings.NewReader(row.output)))
			if got.Status != row.want {
				t.Fatalf("canary status = %s, want %s", got.Status, row.want)
			}
		})
	}
}
func TestObservedChecks(t *testing.T) {
	trial := Parse(strings.NewReader(`{"type":"system","subtype":"init","model":"synthetic-model"}` + "\n" +
		`{"type":"assistant","message":{"model":"synthetic-model","content":[{"type":"tool_use","id":"second","name":"beta"},{"type":"tool_use","id":"first","name":"alpha"}]}}` + "\n" +
		`{"type":"result","subtype":"error_max_turns","num_turns":3,"total_cost_usd":0.25}`))
	trial.InitBeforePrompt = true
	checks := Observe(trial, "synthetic-model")
	want := map[string]string{"session_before_prompt": "unknown", "served_model": "passed", "parallel_emission_order": "passed", "turn_limit": "passed", "dollar_limit": "unknown", "system_prompt": "unknown", "reported_cost": "passed"}
	for _, check := range checks {
		if status, ok := want[check.Name]; ok {
			if check.Status != status {
				t.Fatalf("%s = %+v, want %s", check.Name, check, status)
			}
			delete(want, check.Name)
		}
	}
	if len(want) != 0 {
		t.Fatalf("missing checks %v", want)
	}
	if cost := ReportedCost(trial); cost != "0.25" {
		t.Fatalf("cost = %q", cost)
	}
}
func TestReadOnlyForwarded(t *testing.T) {
	data := []byte(`{"live":{"mcp":{"tools":[{"name":"echo_result","remote_effect":"none"},{"name":"write_item","remote_effect":"writes"},{"name":"read_other","remote_effect":"none"}]}}}`)
	allowed, err := ReadOnlyForwarded(data, []string{"echo_result"})
	if err != nil || len(allowed) != 1 || allowed["echo_result"] != 1 {
		t.Fatalf("allowlist %v: %v", allowed, err)
	}
	all, err := ReadOnlyForwarded(data, nil)
	if err != nil || len(all) != 2 || all["read_other"] != 1 || all["echo_result"] != 1 {
		t.Fatalf("all read-only tools %v: %v", all, err)
	}
	for _, row := range []struct{ name, tool, want string }{
		{"Writer", "write_item", "configured tool is not declared read-only: write_item"},
		{"Undeclared", "missing", "configured tool is not declared read-only: missing"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got, err := ReadOnlyForwarded(data, []string{row.tool})
			if err == nil || err.Error() != row.want || got != nil {
				t.Fatalf("allowlist %v, error %v", got, err)
			}
		})
	}
}

func TestReadOnlyForwardedDuplicateName(t *testing.T) {
	for _, order := range []string{
		`[{"name":"echo_result","remote_effect":"none"},{"name":"echo_result","remote_effect":"writes"}]`,
		`[{"name":"echo_result","remote_effect":"writes"},{"name":"echo_result","remote_effect":"none"}]`,
	} {
		data := []byte(`{"live":{"mcp":{"tools":` + order + `}}}`)
		allowed, err := ReadOnlyForwarded(data, nil)
		if err != nil || len(allowed) != 0 {
			t.Fatalf("a name also declared as a writer was forwarded: %v %v", allowed, err)
		}
	}
}

func TestServedModelMismatch(t *testing.T) {
	trial := Parse(strings.NewReader(`{"type":"assistant","message":{"model":"other-model"}}`))
	for _, check := range Observe(trial, "synthetic-model") {
		if check.Name == "served_model" {
			if check.Status != "failed" {
				t.Fatalf("model check %+v", check)
			}
			return
		}
	}
	t.Fatal("served-model check missing")
}

func TestMissingStreamEvidence(t *testing.T) {
	for _, check := range Observe(Trial{}, "synthetic-model") {
		if check.Status != "unknown" || check.Evidence != "" {
			t.Fatalf("missing evidence %+v", check)
		}
	}
	trial := Parse(strings.NewReader(`{"type":"system","subtype":"init"}`))
	for _, check := range Observe(trial, "synthetic-model") {
		if check.Name == "session_before_prompt" && check.Status != "unknown" {
			t.Fatalf("late init %+v", check)
		}
	}
}

func TestReportedSystemPrompt(t *testing.T) {
	for _, row := range []struct{ name, value, want string }{{"Present", `"synthetic prompt"`, "passed"}, {"Null", `null`, "failed"}} {
		t.Run(row.name, func(t *testing.T) {
			trial := Parse(strings.NewReader(`{"type":"system","subtype":"init","system_prompt":` + row.value + `}`))
			for _, check := range Observe(trial, "synthetic-model") {
				if check.Name == "system_prompt" {
					if check.Status != row.want {
						t.Fatalf("system prompt %+v", check)
					}
					return
				}
			}
			t.Fatal("missing system-prompt check")
		})
	}
}

func TestCanaryEventScope(t *testing.T) {
	clean := `{"type":"assistant","message":{"content":[{"type":"text","text":"clean output"}]}}`
	for _, row := range []struct{ name, marker, stream, want string }{
		{"ResultOnly", "amber-marker", `{"type":"result","result":"amber-marker"}`, "failed"},
		{"SystemOnly", "amber-marker", `{"type":"system","message":{"content":[{"type":"text","text":"amber-marker"}]},"result":"amber-marker"}` + "\n" + clean, "passed"},
		{"UserOnly", "amber-marker", `{"type":"user","message":{"content":[{"type":"text","text":"amber-marker"}]},"result":"amber-marker"}` + "\n" + clean, "passed"},
		{"EmptyMarker", "", clean, "unknown"},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := CanaryCheck("route", row.marker, Parse(strings.NewReader(row.stream)))
			if got.Status != row.want {
				t.Fatalf("canary status = %s, want %s", got.Status, row.want)
			}
		})
	}
}

func TestParallelEmissionOrder(t *testing.T) {
	first := `{"type":"assistant","message":{"id":"msg_A","content":[{"type":"tool_use","id":"toolu_1","name":"mcp__service__echo_result"}]}}`
	result := `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_1","content":"synthetic result"}]}}`
	second := `{"type":"assistant","message":{"id":"msg_A","content":[{"type":"tool_use","id":"toolu_2","name":"mcp__service__echo_error"}]}}`
	writer := `{"type":"assistant","message":{"id":"msg_B","content":[{"type":"tool_use","id":"toolu_3","name":"mcp__service__write_item"}]}}`
	for _, row := range []struct {
		name, stream, status, evidence string
	}{
		{"SplitInterleaved", strings.Join([]string{first, result, second, `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"toolu_2"}]}}`, writer}, "\n"), "passed", "toolu_1:mcp__service__echo_result, toolu_2:mcp__service__echo_error; interleaved=true"},
		{"DifferentMessages", first + "\n" + strings.Replace(second, "msg_A", "msg_B", 1), "unknown", ""},
		{"SingleEvent", `{"type":"assistant","message":{"id":"msg_A","content":[{"type":"tool_use","id":"toolu_1","name":"mcp__service__echo_result"},{"type":"tool_use","id":"toolu_2","name":"mcp__service__echo_error"}]}}` + "\n" + result, "passed", "toolu_1:mcp__service__echo_result, toolu_2:mcp__service__echo_error; interleaved=false"},
		{"MissingIDsSeparate", strings.Replace(first, `"id":"msg_A",`, "", 1) + "\n" + strings.Replace(second, `"id":"msg_A",`, "", 1), "unknown", ""},
		{"MissingIDSingleEvent", `{"type":"assistant","message":{"content":[{"type":"tool_use","id":"toolu_1","name":"mcp__service__echo_result"},{"type":"tool_use","id":"toolu_2","name":"mcp__service__echo_error"}]}}`, "passed", "toolu_1:mcp__service__echo_result, toolu_2:mcp__service__echo_error; interleaved=false"},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, check := range Observe(Parse(strings.NewReader(row.stream)), "synthetic-model") {
				if check.Name == "parallel_emission_order" {
					if check.Status != row.status || check.Evidence != row.evidence {
						t.Fatalf("parallel = %s %q, want %s %q", check.Status, check.Evidence, row.status, row.evidence)
					}
					return
				}
			}
			t.Fatal("parallel check missing")
		})
	}
}
