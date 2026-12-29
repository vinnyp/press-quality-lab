//go:build scripted

package caseassembly

import (
	"encoding/json"
	"testing"
)

// QS15: the independent expectation rejects an unrecognised group help.
func TestU7OracleGroupHelp(t *testing.T) {
	s := map[string]any{"commands": []any{map[string]any{"words": []any{"records"}, "changes_remote": false}, map[string]any{"words": []any{"records", "list"}, "changes_remote": false}}}
	key := oracleKey([]any{"records"})
	h := map[string]oracleHelp{key: {state: "read"}}
	if row := oracleUnstatedCall(s, []any{"records", "purge"}, h); row != nil {
		t.Fatal("positive control", row)
	}
	h[key] = oracleHelp{state: "read", noCommandSection: true}
	row := oracleUnstatedCall(s, []any{"records", "purge"}, h)
	if row == nil || row["help"] != "not_read" {
		t.Fatal(row)
	}
}

// QO8: the independent launch expectation reads unchecked placeholders from
// the subject and retains only the allowed prefix, or no prefix for class.
func TestU7OracleUncheckedPlaceholder(t *testing.T) {
	for _, field := range []string{"writes", "class"} {
		for _, destructive := range []bool{false, true} {
			c, s, in, p, b := startedFixture()
			if destructive {
				c.Input.Scope = []string{"conformance", "destructive"}
			} else {
				c.Input.Scope = []string{"conformance"}
			}
			first := map[string]any{"name": "first", "words": []any{}}
			setup := map[string]any{"name": "setup", "words": []any{"setup"}}
			last := map[string]any{"name": "last", "words": []any{}}
			command := map[string]any{"words": []any{"setup"}, "changes_remote": false, "class": "safe", "writes": false}
			command[field] = map[string]any{"placeholder": "Supply it."}
			s["commands"] = append(oracleArray(s["commands"]), command)
			s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{first, setup, last}}}
			b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n  setup  setup\n", 0), startedHelpRecording([]any{"setup", "--help"}, "Usage: setup\n", 0)}
			for _, name := range []string{"first", "last"} {
				addStartedCheck(in, p, name, map[string]any{"runbook": "book", "step": name, "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
			}
			o := startedOracle{subject: s}
			addStartedRun(b, o.stepKey("book", first), "", 0)
			got, err := OfflineStartedCalls(c, s, in, p, b)
			want := 3
			if field == "class" && !destructive {
				want = 2
			}
			if err != nil || len(got) != want {
				t.Fatalf("%s destructive %v got %v err %v want %d", field, destructive, got, err, want)
			}
		}
	}
}

// QS15: OfflineStartedCalls also applies read-in-full to non-root help.
func TestU7OracleGroupStarts(t *testing.T) {
	c, s, in, p, b := startedFixture()
	s["commands"] = []any{map[string]any{"words": []any{"records"}, "changes_remote": false, "class": "safe", "writes": false}, map[string]any{"words": []any{"records", "list"}, "changes_remote": false, "class": "safe", "writes": false}}
	b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n  records  records\n", 0), startedHelpRecording([]any{"records", "--help"}, "Usage: records\n", 0)}
	step := map[string]any{"name": "purge", "words": []any{"records", "purge"}}
	s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{step}}}
	addStartedCheck(in, p, "purge", map[string]any{"runbook": "book", "step": "purge", "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
	got, err := OfflineStartedCalls(c, s, in, p, b)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v err %v", got, err)
	}
}

// QS5/QO8 and section 2: a placeholder in the second secret command suppresses
// both calls, independently of the engine's collected evidence.
func TestU7OracleSecretPlaceholder(t *testing.T) {
	c, s, in, p, b := startedFixture()
	s["commands"] = append(oracleArray(s["commands"]), map[string]any{"words": []any{"second"}, "changes_remote": false, "class": "safe", "writes": map[string]any{"placeholder": "Supply writes."}})
	b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n  second  second\n", 0), startedHelpRecording([]any{"second", "--help"}, "Usage: second\n", 0)}
	s["secret"] = map[string]any{"commands": []any{[]any{}, []any{"second"}}}
	addStartedCheck(in, p, "secret", map[string]any{"probe": "planted_secret", "parameters": map[string]any{"commands": []any{map[string]any{"words": []any{}}, map[string]any{"words": []any{"second"}}}}})
	got, err := OfflineStartedCalls(c, s, in, p, b)
	if err != nil || len(got) != 2 {
		t.Fatalf("got %v err %v", got, err)
	}
}

// QA4 and section 2: the independent expectation starts a computation after
// the step crashes or cannot start, before deciding that step's outcome.
func TestU7OracleComputationAfterFailure(t *testing.T) {
	for _, kind := range []string{"signal", "could_not_start"} {
		c, s, in, p, b := startedFixture()
		step := map[string]any{"name": "first", "words": []any{}}
		s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{step}}}
		comp := map[string]any{"argv": []any{"computations/value"}, "captures": []any{}}
		addStartedCheck(in, p, "first", map[string]any{"runbook": "book", "step": "first", "predicate": "exit_code", "expected": map[string]any{"computation": comp}})
		o := startedOracle{subject: s}
		addStartedRun(b, o.stepKey("book", step), "", 0)
		invocation := oracleObject(oracleArray(b["invocations"])[1])
		run := oracleObject(oracleArray(invocation["confined"])[0])
		if kind == "signal" {
			run["end"] = map[string]any{"kind": "signal", "signal": 11}
		} else {
			run["markers"] = map[string]any{"could_not_start": true}
		}
		key := startedKey(nil, []any{}, nil, "scratch", "book", "first")
		key["computation"] = comp["argv"]
		addStartedRun(b, key, "0", 0)
		computation := oracleObject(oracleArray(b["invocations"])[2])
		oracleObject(oracleArray(computation["confined"])[0])["printed_value"] = map[string]any{"value": json.Number("0")}
		got, err := OfflineStartedCalls(c, s, in, p, b)
		if err != nil || len(got) != 3 {
			t.Fatalf("%s got %v err %v", kind, got, err)
		}
	}
}
