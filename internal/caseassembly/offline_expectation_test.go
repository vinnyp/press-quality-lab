//go:build scripted

package caseassembly

import (
	"reflect"
	"testing"
)

func TestOfflineExpectationSurface(t *testing.T) {
	declared := []any{map[string]any{"words": []any{"records"}}, map[string]any{"words": []any{"records", "get"}}}
	for _, row := range []struct {
		name     string
		pre      map[string]any
		commands []any
		want     bool
	}{
		{"discovery", map[string]any{"probe": "discovery"}, declared, true},
		{"undeclared_bare", map[string]any{"probe": "bare", "words": []any{}}, declared, true},
		{"declared_bare", map[string]any{"probe": "bare", "words": []any{}}, append([]any{map[string]any{"words": []any{}}}, declared...), false},
		{"long_help", map[string]any{"words": []any{"records", "--help"}}, declared, true},
		{"short_help", map[string]any{"words": []any{"records", "-h"}}, declared, true},
		{"root_help", map[string]any{"words": []any{"help", "records"}}, declared, true},
		{"command_help", map[string]any{"words": []any{"records", "get", "help"}}, declared, true},
		{"help_argument", map[string]any{"words": []any{"records", "get", "42", "help"}}, declared, false},
		{"offline_help_ignored", map[string]any{"words": []any{"records"}, "offline_args": []any{"--help"}}, declared, false},
		{"earlier_ignored", map[string]any{"words": []any{"records", "--help"}, "earlier": []any{"ordinary"}}, declared, true},
		{"no_secret_calls", map[string]any{"probe": "planted_secret", "parameters": map[string]any{}}, declared, false},
		{"secret_all", map[string]any{"probe": "planted_secret", "parameters": map[string]any{"commands": []any{map[string]any{"words": []any{"records", "-h"}}, map[string]any{"words": []any{"help"}}}}}, declared, true},
		{"secret_mixed", map[string]any{"probe": "planted_secret", "parameters": map[string]any{"commands": []any{map[string]any{"words": []any{"records", "-h"}}, map[string]any{"words": []any{"records"}}}}}, declared, false},
		{"refusal_args", map[string]any{"probe": "refusal", "words": []any{"records"}, "parameters": map[string]any{"args": []any{"--help"}, "confirm": map[string]any{"args": []any{"--yes"}}}}, declared, true},
		{"flag_target_bare", map[string]any{"probe": "unknown_flag", "words": []any{}}, declared, true},
		{"flag_target_command", map[string]any{"probe": "unknown_flag", "words": []any{}}, append(append([]any{}, declared...), map[string]any{"words": []any{"--pql-no-such-flag-7b3e"}}), false},
		{"ordinary", map[string]any{"words": []any{"records"}}, declared, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := Case{Expect: map[string]any{"judge_output": map[string]any{"rulebook_version": "1.0"}}}
			c.Input.Mode = "offline"
			check := map[string]any{"id": "renamed_check", "kind": "plain"}
			input := map[string]any{"required": []any{check}}
			if err := CompleteOfflineExpectation(&c, input, map[string]any{"commands": row.commands}, map[string]any{"renamed_check": row.pre}); err != nil {
				t.Fatal(err)
			}
			mark, present := check["surface"]
			if present != row.want || present && mark != true {
				t.Fatalf("surface=%v present=%v want=%v", mark, present, row.want)
			}
		})
	}
}

func TestOfflineExpectationVersionScope(t *testing.T) {
	for _, mode := range []string{"offline", "live", "replay"} {
		t.Run(mode, func(t *testing.T) {
			baseline := map[string]any{"rulebook_version": "1.0"}
			output := map[string]any{"rulebook_version": "1.0", "unchanged": "value"}
			c := Case{Expect: map[string]any{"judge_output": output}}
			c.Input.Mode = mode
			input := map[string]any{"baseline": baseline}
			if err := CompleteOfflineExpectation(&c, input, nil, nil); err != nil {
				t.Fatal(err)
			}
			version := "1.0"
			if mode == "offline" {
				version = "1.1"
			}
			if !reflect.DeepEqual(c.Expect["judge_output"], map[string]any{"rulebook_version": version, "unchanged": "value"}) {
				t.Fatal(c.Expect["judge_output"])
			}
			if !reflect.DeepEqual(baseline, map[string]any{"rulebook_version": "1.0"}) {
				t.Fatal("baseline changed", baseline)
			}
		})
	}
}

func TestOfflineOutputBaselineVersion(t *testing.T) {
	baseline := map[string]any{"entries": []any{
		map[string]any{"check_id": "fresh", "rulebook_version": "1.0"},
		map[string]any{"check_id": "carried", "rulebook_version": "1.0"},
	}}
	c := Case{Expect: map[string]any{"judge_output": map[string]any{
		"rulebook_version": "1.0", "anchor": map[string]any{"baseline": baseline},
		"checks": []any{map[string]any{"id": "fresh", "result": "held_crediting"}, map[string]any{"id": "carried", "result": "out_of_scope"}},
	}}}
	c.Input.Mode = "offline"
	input := map[string]any{"baseline": baseline}
	if err := CompleteOfflineExpectation(&c, input, nil, nil); err != nil {
		t.Fatal(err)
	}
	output := requireFixtureType[map[string]any](t, c.Expect["judge_output"])
	entries := requireFixtureType[[]any](t, requireFixtureType[map[string]any](t, requireFixtureType[map[string]any](t, output["anchor"])["baseline"])["entries"])
	if requireFixtureType[map[string]any](t, entries[0])["rulebook_version"] != "1.1" {
		t.Fatal("new output baseline entry version not completed")
	}
	if requireFixtureType[map[string]any](t, entries[1])["rulebook_version"] != "1.0" {
		t.Fatal("N7 carried entry changed")
	}
	if requireFixtureType[map[string]any](t, requireFixtureType[[]any](t, baseline["entries"])[0])["rulebook_version"] != "1.0" {
		t.Fatal("input baseline version changed")
	}
}
