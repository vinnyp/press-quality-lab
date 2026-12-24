package steering

import (
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func fixture() Condition {
	return Condition{Served: "served", Forwarded: []string{"z", "a"}, Model: "model", Text: "find", Acceptable: []string{"a"}, Framing: "frame", DeclaredCount: 16, Rulebook: "1.0", CollectorRevision: 1}
}

// LS11: a changed served-list digest changes the condition and pool identity.
func TestConditionComponents(t *testing.T) {
	base := fixture()
	original, err := base.Pool("check")
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name   string
		change func(*Condition)
	}{
		{"ServedAnnotation", func(c *Condition) { c.Served = "changed_annotation_digest" }},
		{"Forwarded", func(c *Condition) { c.Forwarded = []string{"a"} }},
		{"Model", func(c *Condition) { c.Model = "other" }},
		{"Sampling", func(c *Condition) { c.Sampling = strictjson.Object{"temperature": strictjson.Number("1")} }},
		{"Text", func(c *Condition) { c.Text = "other" }},
		{"Acceptable", func(c *Condition) { c.Acceptable = []string{"z"} }},
		{"Forbidden", func(c *Condition) { c.Forbidden = []string{"z"} }},
		{"Framing", func(c *Condition) { c.Framing = "other" }},
		{"DeclaredCount", func(c *Condition) { c.DeclaredCount = 40 }},
		{"Rulebook", func(c *Condition) { c.Rulebook = "2.0" }},
		{"CollectorRevision", func(c *Condition) { c.CollectorRevision = 2 }},
	} {
		t.Run(row.name, func(t *testing.T) {
			changed := fixture()
			row.change(&changed)
			got, err := changed.Pool("check")
			if err != nil {
				t.Fatal(err)
			}
			if got == original {
				t.Fatal("changed component reused pool")
			}
		})
	}
	canonical, err := base.Canonical()
	if err != nil {
		t.Fatal(err)
	}
	want := `{"collector_revision":1,"declared_count":16,"forwarded":["a","z"],"framing":"frame","model":"model","prompt":{"acceptable":["a"],"forbidden":[],"text":"find"},"rulebook":"1.0","sampling":null,"scheme":"pql-steering-condition-1","served":"served"}`
	if string(canonical) != want {
		t.Fatalf("canonical %s", canonical)
	}
	for _, version := range []string{"2.1.346 (Claude Code)", "3.0 (Claude Code)"} {
		// Version metadata is deliberately outside the condition's public input.
		t.Run(strings.ReplaceAll(strings.Fields(version)[0], ".", "_"), func(t *testing.T) {
			got, err := fixture().Pool("check")
			if err != nil || got != original {
				t.Fatalf("version changed pool: %v %v", got, err)
			}
		})
	}
	reordered := fixture()
	reordered.Forwarded = []string{"a", "z"}
	got, err := reordered.Pool("check")
	if err != nil || got != original {
		t.Fatalf("set order changed pool %v %v", got, err)
	}
}

func trials(n, k int) []Trial {
	result := make([]Trial, n)
	for i := range result {
		result[i] = Trial{Outcome: "not_held", End: "result", Tier: "scripted"}
		if i < k {
			result[i].Outcome = "held"
		}
	}
	return result
}

func TestPoolScenarios(t *testing.T) {
	for _, row := range []struct {
		name                             string
		entries                          []Trial
		tier                             string
		scored, held, errored, remaining int
		replace                          []int
	}{
		{"Green", trials(16, 16), "scripted", 16, 16, 0, 0, nil},
		{"Red", trials(16, 0), "scripted", 16, 0, 0, 0, nil},
		{"Threshold", trials(40, 32), "scripted", 40, 32, 0, 0, nil},
		{"AllAgree", trials(40, 40), "scripted", 40, 40, 0, 0, nil},
		{"OneToReplace", append(trials(15, 15), Trial{Tier: "scripted", End: "harness_stop", ErroredRow: "gateway_failure"}), "scripted", 15, 15, 1, 1, []int{15}},
		{"ReplacementFilled", append(append(trials(15, 15), Trial{Tier: "scripted", End: "harness_stop", ErroredRow: "gateway_failure"}), trials(1, 1)...), "scripted", 16, 16, 1, 0, []int{15}},
		{"WrongTier", trials(16, 16), "live", 0, 0, 0, 16, nil},
		{"Stall", []Trial{{Tier: "scripted", End: "turn_limit", Outcome: "not_held"}}, "scripted", 1, 0, 0, 15, nil},
		{"Timeout", []Trial{{Tier: "scripted", End: "timeout", Outcome: "not_held"}}, "scripted", 1, 0, 0, 15, nil},
		{"Undelivered", []Trial{{Tier: "scripted", End: "harness_stop", ErroredRow: "model_service"}}, "scripted", 0, 0, 1, 16, []int{0}},
		{"TrailingError", append(trials(16, 16), Trial{Tier: "scripted", End: "harness_stop", ErroredRow: "model_service"}), "scripted", 16, 16, 0, 0, nil},
	} {
		t.Run(row.name, func(t *testing.T) {
			declared := 16
			if row.name == "Threshold" || row.name == "AllAgree" {
				declared = 40
			}
			c := Count(row.entries, declared, row.tier)
			if c.Scored != row.scored || c.Held != row.held || c.Errored != row.errored || c.Remaining != row.remaining || !reflect.DeepEqual(c.ReplaceIndices, row.replace) {
				t.Fatalf("counts %+v", c)
			}
		})
	}
	if DerivedMinimum != 16 {
		t.Fatalf("minimum %d", DerivedMinimum)
	}
}

func TestOrderAndCertainty(t *testing.T) {
	errors := []Trial{}
	for range 5 {
		errors = append(errors, Trial{Tier: "scripted", ErroredRow: "model_service", End: "result"})
	}
	for _, row := range []struct {
		name        string
		entries     []Trial
		want        string
		certain     bool
		replacement int
	}{
		{"Empty", nil, "first", false, 5},
		{"AtErrorCap", errors[:4], "first", false, 1},
		{"Certain", errors, "second", true, 0},
		{"Full", trials(16, 16), "second", false, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			prompts := []PromptPool{{"first", 16, row.entries}, {"second", 16, nil}}
			c := Count(row.entries, 16, "scripted")
			if got := NextPrompt(prompts, "scripted"); got != row.want || c.CertainP0 != row.certain || c.ReplacementMax != row.replacement {
				t.Fatalf("next %s counts %+v", got, c)
			}
		})
	}
}

func TestRunStops(t *testing.T) {
	errored := Trial{ErroredRow: "model_service"}
	for _, row := range []struct {
		name    string
		entries []Trial
		changed bool
		want    string
	}{
		{"OneError", []Trial{errored}, false, ""},
		{"AcrossPrompts", []Trial{errored, errored}, false, "errored_in_a_row"},
		{"CountedResets", []Trial{errored, {}, errored}, false, ""},
		{"RecoveryBetweenErrors", []Trial{errored, {ErroredRow: "recovered"}, errored}, false, "errored_in_a_row"},
		{"RecoveryExcluded", []Trial{{ErroredRow: "recovered"}, errored}, false, ""},
		{"InterruptFirst", []Trial{errored, {ErroredRow: "operator_interrupt"}}, true, "interrupt"},
		{"RequestFirst", []Trial{errored, {ErroredRow: "request_bound"}}, true, "request_bound"},
		{"RunFirst", []Trial{errored, {ErroredRow: "usage_limit"}}, true, "run_error"},
		{"Relay", []Trial{{ErroredRow: "relay_failure"}}, false, "run_error"},
		{"Credential", []Trial{{ErroredRow: "claude_credential_seen"}}, false, "run_error"},
		{"ModelFirst", []Trial{errored, errored}, true, "model_changed"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := TrialEndStop(row.entries, row.changed); got != row.want {
				t.Fatalf("stop %q want %q", got, row.want)
			}
		})
	}
	for _, row := range []struct{ row, want string }{{"launch_interrupted", "interrupt"}, {"launch_agent", "launch_failed"}, {"", ""}} {
		if got := LaunchStop(row.row); got != row.want {
			t.Fatalf("launch %s", got)
		}
	}
	for _, row := range []struct {
		name    string
		entries []Trial
		cap     bool
		want    string
	}{{"CompleteBeforeCap", trials(16, 16), true, "completed"}, {"Cap", nil, true, "cap_reached"}, {"Continue", nil, false, ""}} {
		t.Run(row.name, func(t *testing.T) {
			if got := BeforeLaunchStop([]PromptPool{{"first", 16, row.entries}}, "scripted", row.cap); got != row.want {
				t.Fatalf("stop %s", got)
			}
		})
	}
}

func TestFramingAndServedModel(t *testing.T) {
	got, err := FramingDigest(strictjson.Object{"refusal": "no"}, strictjson.Object{"turn_limit": strictjson.Number("12")})
	if err != nil {
		t.Fatal(err)
	}
	other, err := FramingDigest(strictjson.Object{"refusal": "yes"}, strictjson.Object{"turn_limit": strictjson.Number("12")})
	if err != nil || got == other {
		t.Fatalf("framing failed to change %s %v", got, err)
	}

	for _, row := range []struct {
		models []string
		want   string
	}{{nil, "plan"}, {[]string{"<synthetic>", "plan"}, "plan"}, {[]string{"plan", "other", "third"}, "other"}} {
		if got := ServedModel("plan", row.models); got != row.want {
			t.Fatalf("model %s", got)
		}
	}
}

func TestToolListStops(t *testing.T) {
	for _, row := range []struct {
		name    string
		changed bool
		prompt  PromptTools
		want    Stop
	}{
		{"Continue", false, PromptTools{"first", []string{"read"}, nil}, Stop{}},
		{"ChangedFirst", true, PromptTools{"first", []string{"absent"}, nil}, Stop{Kind: "condition_changed"}},
		{"AcceptableAbsent", false, PromptTools{"first", []string{"absent"}, nil}, Stop{"prompt_tool_absent", "first", "absent"}},
		{"ForbiddenAbsent", false, PromptTools{"first", []string{"read"}, []string{"absent"}}, Stop{"prompt_tool_absent", "first", "absent"}},
		{"Vacuous", false, PromptTools{"first", []string{"read", "write"}, nil}, Stop{"prompt_vacuous", "first", ""}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := ToolListStop(row.changed, []string{"read", "write"}, []PromptTools{row.prompt}); got != row.want {
				t.Fatalf("stop %+v want %+v", got, row.want)
			}
		})
	}
}

func TestPoolCountsSpan(t *testing.T) {
	entries := append(trials(15, 15), Trial{Tier: "scripted", End: "no_result", ErroredRow: "transcript_truncated"})
	entries = append(entries, trials(1, 1)...)
	entries = append(entries, Trial{Tier: "scripted", End: "harness_stop", ErroredRow: "gateway_failure"})
	got := Count(entries, 16, "scripted")
	if got.Trials != 18 || got.Errored != 1 || !reflect.DeepEqual(got.Ends, map[string]int{"result": 16, "no_result": 1, "harness_stop": 1}) || !reflect.DeepEqual(got.Errors, map[string]int{"transcript_truncated": 1, "gateway_failure": 1}) {
		t.Fatalf("counts %+v", got)
	}
}

func TestToolListPrecedence(t *testing.T) {
	for _, row := range []struct {
		name    string
		prompts []PromptTools
		want    Stop
	}{
		{"AbsentBeforeVacuous", []PromptTools{{"first", []string{"read", "write"}, nil}, {"second", []string{"absent"}, nil}}, Stop{"prompt_tool_absent", "second", "absent"}},
		{"ToolCodePointOrder", []PromptTools{{"first", []string{"z_absent"}, []string{"a_absent"}}}, Stop{"prompt_tool_absent", "first", "a_absent"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			if got := ToolListStop(false, []string{"read", "write"}, row.prompts); got != row.want {
				t.Fatalf("stop %+v want %+v", got, row.want)
			}
		})
	}
}
