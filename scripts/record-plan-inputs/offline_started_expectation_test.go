package main

import (
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
)

func startedHelpRecording(words []any, text string, exit int) any {
	inv := oracleObject(discoveryRecording(words, text, exit))
	inv["key"] = startedKey(words, []any{}, nil, "empty", nil, nil)
	return inv
}

func startedFixture() (Case, map[string]any, map[string]any, map[string]any, map[string]any) {
	c := discoveryCase()
	subject := map[string]any{"binary": "bin/subject", "seed": "seed", "store": "data.json", "commands": []any{
		map[string]any{"words": []any{}, "class": "safe", "writes": false, "changes_remote": false, "exit_codes": []any{0}},
	}}
	input := map[string]any{"required": []any{}}
	preimages := map[string]any{}
	behaviour := map[string]any{"invocations": []any{startedHelpRecording([]any{"--help"}, "Usage: subject\n", 0)}}
	return c, subject, input, preimages, behaviour
}

func addStartedCheck(input, preimages map[string]any, id string, pre map[string]any) {
	input["required"] = append(oracleArray(input["required"]), map[string]any{"id": id})
	preimages[id] = pre
}

func addStartedRun(behaviour map[string]any, key map[string]any, stdout string, exit int) {
	behaviour["invocations"] = append(oracleArray(behaviour["invocations"]), map[string]any{
		"key": key, "run": map[string]any{
			"end":    map[string]any{"kind": "exit", "code": exit},
			"stdout": map[string]any{"bytes": len(stdout), "kept": base64.StdEncoding.EncodeToString([]byte(stdout))},
			"stderr": map[string]any{"bytes": 0, "kept": ""},
		},
	})
}

func TestOfflineStartedComparisonRejectsDroppedAndAddedCall(t *testing.T) {
	// QE19/QT6 mutations: remove a call and introduce an otherwise valid key.
	a := startedKey([]any{}, []any{}, nil, "seed", nil, nil)
	b := startedKey([]any{"extra"}, []any{}, nil, "seed", nil, nil)
	if err := CompareOfflineStartedCalls([]any{a}, []any{a, a}); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name     string
		actual   []any
		fragment string
	}{
		{"dropped", []any{}, "missing calls (1)"},
		{"added", []any{a, b}, "added calls (1)"},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := CompareOfflineStartedCalls([]any{a}, row.actual)
			if err == nil || !strings.Contains(err.Error(), row.fragment) {
				t.Fatalf("%v", err)
			}
		})
	}
}

func TestOfflineStartedBadInputCallsSurviveFailedControl(t *testing.T) {
	// Section 2/QP15: ordinary failure never suppresses the probe's own run.
	c, s, in, p, b := startedFixture()
	addStartedCheck(in, p, "flag", map[string]any{"probe": "unknown_flag", "words": []any{}, "offline_args": []any{}})
	addStartedCheck(in, p, "long", map[string]any{"probe": "long_argument", "words": []any{}, "offline_args": []any{}})
	ordinary := startedKey([]any{}, []any{}, nil, "seed", nil, nil)
	flag := startedKey([]any{"--pql-no-such-flag-7b3e"}, []any{}, nil, "seed", nil, nil)
	long := startedKey([]any{strings.Repeat("a", 4096)}, []any{}, nil, "seed", nil, nil)
	addStartedRun(b, ordinary, "", 3)
	got, err := OfflineStartedCalls(c, s, in, p, b)
	if err != nil {
		t.Fatal(err)
	}
	discovery, err := OfflineDiscoveryCalls(c, s, b)
	if err != nil {
		t.Fatal(err)
	}
	if err := CompareOfflineStartedCalls(append(discovery, ordinary, flag, long), got); err != nil {
		t.Fatal(err)
	}
}

func TestOfflineStartedQD4AndQD5(t *testing.T) {
	for _, exit := range []int{0, 2} {
		c, s, in, p, b := startedFixture()
		s["commands"] = append(oracleArray(s["commands"]), map[string]any{"words": []any{"missing"}, "class": "safe", "writes": false, "changes_remote": false})
		// A section exists, but the declared command is absent.
		b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n", exit)}
		addStartedCheck(in, p, "bare", map[string]any{"probe": "bare", "words": []any{}, "offline_args": []any{}})
		got, err := OfflineStartedCalls(c, s, in, p, b)
		want := 1
		if exit != 0 {
			want = 2
		}
		if err != nil || len(got) != want {
			t.Fatalf("help exit %d: %d calls, %v; want %d", exit, len(got), err, want)
		}
	}
}

func TestOfflineStartedNonlocalAndPlaceholders(t *testing.T) {
	for _, reason := range []string{"remote", "unstated", "seed", "store", "class", "writes"} {
		t.Run(reason, func(t *testing.T) {
			c, s, in, p, b := startedFixture()
			cmd := oracleObject(oracleArray(s["commands"])[0])
			switch reason {
			case "remote":
				cmd["changes_remote"] = true
			case "unstated":
				delete(cmd, "changes_remote")
			case "seed", "store":
				s[reason] = map[string]any{"placeholder": "Supply it."}
			default:
				cmd[reason] = map[string]any{"placeholder": "Supply it."}
			}
			addStartedCheck(in, p, "bare", map[string]any{"probe": "bare", "words": []any{}, "offline_args": []any{}})
			got, err := OfflineStartedCalls(c, s, in, p, b)
			if err != nil || len(got) != 1 {
				t.Fatalf("got %v, %v", got, err)
			}
		})
	}
}

func TestOfflineStartedRunbookStopsAfterFailedCheck(t *testing.T) {
	// QA7: a failing predicate prevents the next step and its computation.
	for _, exit := range []int{0, 1} {
		c, s, in, p, b := startedFixture()
		first := map[string]any{"name": "first", "words": []any{}}
		second := map[string]any{"name": "second", "words": []any{}}
		s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{first, second}}}
		addStartedCheck(in, p, "first", map[string]any{"probe": nil, "runbook": "book", "step": "first", "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
		addStartedCheck(in, p, "second", map[string]any{"probe": nil, "runbook": "book", "step": "second", "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
		oracle := startedOracle{subject: s}
		addStartedRun(b, oracle.stepKey("book", first), "", exit)
		addStartedRun(b, oracle.stepKey("book", second), "", 0)
		got, err := OfflineStartedCalls(c, s, in, p, b)
		want := 2
		if exit == 0 {
			want = 3
		}
		if err != nil || len(got) != want {
			t.Fatalf("exit %d: got %d, %v; want %d", exit, len(got), err, want)
		}
	}
}

func TestOfflineStartedRunbookDependencies(t *testing.T) {
	for _, tail := range []string{"selected", "outside", "remote", "unstated", "placeholder"} {
		t.Run(tail, func(t *testing.T) {
			c, s, in, p, b := startedFixture()
			first := map[string]any{"name": "setup", "words": []any{}}
			second := map[string]any{"name": "target", "words": []any{"target"}}
			command := map[string]any{"words": []any{"target"}, "class": "safe", "writes": false, "changes_remote": false}
			s["commands"] = append(oracleArray(s["commands"]), command)
			b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n  target  target\n", 0), startedHelpRecording([]any{"target", "--help"}, "Usage: target\n", 0)}
			s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{first, second}}}
			switch tail {
			case "remote":
				command["changes_remote"] = true
			case "unstated":
				delete(command, "changes_remote")
			case "placeholder":
				command["class"] = map[string]any{"placeholder": "Supply its class."}
			}
			if tail != "outside" {
				addStartedCheck(in, p, "target", map[string]any{"runbook": "book", "step": "target", "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
			}
			oracle := startedOracle{subject: s}
			addStartedRun(b, oracle.stepKey("book", first), "", 0)
			addStartedRun(b, oracle.stepKey("book", second), "", 0)
			got, err := OfflineStartedCalls(c, s, in, p, b)
			want := 2
			if tail == "selected" {
				want = 4
			}
			// QO8: an unknown class without destructive blocks the whole book.
			if err != nil || len(got) != want {
				t.Fatalf("%d calls, %v; want %d", len(got), err, want)
			}
		})
	}
}

func TestOfflineStartedComputations(t *testing.T) {
	// Section 2 and QA4/QA6: wrong subject exit does not suppress computation;
	// a cut capture does, and a failed computation prevents the later step.
	for _, condition := range []string{"success", "wrong_exit", "cut_capture", "failed_computation", "wrong_expected_type"} {
		t.Run(condition, func(t *testing.T) {
			c, s, in, p, b := startedFixture()
			first := map[string]any{"name": "first", "words": []any{}}
			second := map[string]any{"name": "second", "words": []any{}}
			third := map[string]any{"name": "third", "words": []any{}}
			s["runbooks"] = []any{map[string]any{"name": "book", "steps": []any{first, second, third}}}
			computation := map[string]any{"argv": []any{"computations/read.sh", "{CAPTURE:first}"}, "captures": []any{"first"}}
			addStartedCheck(in, p, "second", map[string]any{"runbook": "book", "step": "second", "predicate": "exit_code", "expected": map[string]any{"computation": computation}})
			addStartedCheck(in, p, "third", map[string]any{"runbook": "book", "step": "third", "predicate": "exit_code", "expected": map[string]any{"literal": json.Number("0")}})
			oracle := startedOracle{subject: s}
			addStartedRun(b, oracle.stepKey("book", first), "first", 0)
			if condition == "cut_capture" {
				inv := oracleObject(oracleArray(b["invocations"])[1])
				oracleObject(oracleObject(inv["run"])["stdout"])["cut"] = true
			}
			exit := 0
			if condition == "wrong_exit" {
				exit = 1
			}
			addStartedRun(b, oracle.stepKey("book", second), "", exit)
			addStartedRun(b, oracle.stepKey("book", third), "", 0)
			key := startedKey(nil, []any{}, nil, "scratch", "book", "second")
			key["computation"] = computation["argv"]
			addStartedRun(b, key, "0", 0)
			inv := oracleObject(oracleArray(b["invocations"])[4])
			run := oracleObject(inv["run"])
			run["printed_value"] = map[string]any{"value": json.Number("0")}
			if condition == "failed_computation" {
				oracleObject(run["end"])["code"] = 1
			}
			if condition == "wrong_expected_type" {
				run["printed_value"] = map[string]any{"value": "0"}
			}
			got, err := OfflineStartedCalls(c, s, in, p, b)
			want := 5
			if condition == "wrong_exit" || condition == "failed_computation" || condition == "wrong_expected_type" {
				want = 4
			}
			if condition == "cut_capture" {
				want = 3
			}
			if err != nil || len(got) != want {
				t.Fatalf("%d calls, %v; want %d", len(got), err, want)
			}
		})
	}
}

func TestOfflineStartedRefusalCalls(t *testing.T) {
	// QP20/QT5: every table row has its own role; preimage env values are
	// already digests (QE2), and no offline args/env/stdin enter these calls.
	for _, readBack := range []bool{false, true} {
		for _, position := range []string{"after_words", "end"} {
			p := map[string]any{"args": []any{"item"}, "confirm": map[string]any{"args": []any{"--yes"}, "position": position}, "env": map[string]any{"MODE": "already-a-digest"}}
			if readBack {
				p["read_back"] = map[string]any{"words": []any{"list"}, "args": []any{"--json"}}
			}
			pre := map[string]any{"probe": "refusal", "words": []any{"remove"}, "offline_args": []any{}, "parameters": p}
			got, err := (startedOracle{}).generated(pre)
			if err != nil {
				t.Fatal(err)
			}
			wantRoles := []string{"unconfirmed", "flag", "confirmed"}
			if readBack {
				wantRoles = []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}
			}
			if len(got) != len(wantRoles) {
				t.Fatalf("got %d calls, want %d", len(got), len(wantRoles))
			}
			for index, role := range wantRoles {
				k := oracleObject(got[index])
				r := oracleObject(k["refusal"])
				if r["role"] != role || oracleObject(r["env"])["MODE"] != "already-a-digest" || len(oracleArray(k["offline_args"])) != 0 || len(oracleArray(k["env"])) != 0 || k["stdin"] != nil {
					t.Fatal(k)
				}
				if role == "confirmed" {
					want := []any{"remove", "item", "--yes"}
					if position == "after_words" {
						want = []any{"remove", "--yes", "item"}
					}
					if oracleKey(k["words"]) != oracleKey(want) {
						t.Fatal(k)
					}
				}
			}
		}
	}
}

func TestOfflineStartedAuthoredPredicates(t *testing.T) {
	for _, row := range []struct {
		predicate, stdout, stderr string
		value                     any
		path                      string
		held                      bool
	}{
		{"stdout_json_equals", `{"n":1.0}`, "", map[string]any{"n": json.Number("1e0")}, "", true},
		{"stdout_json_equals", `{"n":1,"n":1}`, "", map[string]any{"n": json.Number("1")}, "", false},
		{"stdout_json_equals", `null garbage`, "", nil, "", false},
		{"stdout_json_equals", `1e9999`, "", json.Number("10e9998"), "", true},
		{"stdout_json_equals", `9007199254740992`, "", json.Number("9007199254740993"), "", false},
		{"json_path_equals", `{"a/b":["x"]}`, "", "x", "/a~1b/0", true},
		{"json_path_equals", `["x"]`, "", "x", "/00", false},
		{"row_count", `{"rows":[1,2]}`, "", json.Number("2"), "/rows", true},
		{"stdout_equals", "exact\n", "", "exact\n", "", true},
		{"stdout_contains", "before needle after", "", "needle", "", true},
		{"stdout_not_contains", "other", "", "needle", "", true},
		{"stderr_contains", "", "error: bad", "bad", "", true},
		{"stdout_empty", "", "", nil, "", true},
		{"stdout_bytes_at_most", "four", "", json.Number("4"), "", true},
	} {
		t.Run(row.predicate+row.stdout, func(t *testing.T) {
			_, s, _, _, b := startedFixture()
			key := startedKey([]any{}, []any{}, nil, "runbook", "book", "step")
			addStartedRun(b, key, row.stdout, 0)
			inv := oracleObject(oracleArray(b["invocations"])[1])
			run := oracleObject(inv["run"])
			run["stderr"] = map[string]any{"bytes": len(row.stderr), "kept": base64.StdEncoding.EncodeToString([]byte(row.stderr))}
			pre := map[string]any{"predicate": row.predicate, "path": row.path, "expected": map[string]any{"literal": row.value}}
			got, _, err := (startedOracle{subject: s}).authored(pre, key, run)
			if err != nil || got != row.held {
				t.Fatalf("held %v, %v; want %v", got, err, row.held)
			}
		})
	}
}

func TestOfflineStartedForeignBaseline(t *testing.T) {
	// QR22: a foreign baseline ends a grade before discovery; an anchor starts.
	c, s, in, p, b := startedFixture()
	baselineName := "baseline.json"
	c.Input.Baseline = &baselineName
	for _, request := range []string{"grade", "anchor"} {
		c.Input.Request = request
		got, err := OfflineStartedCalls(c, s, in, p, b, map[string]any{"baseline_version": "1.5", "lane": "offline"})
		want := 0
		if request == "anchor" {
			want = 1
		}
		if err != nil || len(got) != want {
			t.Fatalf("%s: %d calls, %v; want %d", request, len(got), err, want)
		}
	}
}

func TestOfflineStartedBaselineRules(t *testing.T) {
	rules, err := OfflineRulesExpectation("../..")
	if err != nil {
		t.Fatal(err)
	}
	for _, kind := range []string{"current", "judge_changed", "collection_changed", "live", "judge_placeholder", "conformance_placeholder", "both_placeholders"} {
		baseline := map[string]any{"baseline_version": "2.0", "lane": "offline", "rules": map[string]any{"judge": oracleObject(rules["judge"])["digest"], "conformance": oracleObject(rules["conformance"])["digest"], "approved": nil}}
		switch kind {
		case "judge_placeholder":
			oracleObject(baseline["rules"])["judge"] = "{JUDGE_RULES}"
		case "conformance_placeholder":
			oracleObject(baseline["rules"])["conformance"] = "{CONFORMANCE_RULES}"
		case "both_placeholders":
			oracleObject(baseline["rules"])["judge"] = "{JUDGE_RULES}"
			oracleObject(baseline["rules"])["conformance"] = "{CONFORMANCE_RULES}"
		case "judge_changed":
			oracleObject(baseline["rules"])["judge"] = strings.Repeat("0", 64)
		case "collection_changed":
			oracleObject(baseline["rules"])["conformance"] = strings.Repeat("0", 64)
		case "live":
			baseline["lane"] = "live"
			baseline["baseline_version"] = "1.5"
		}
		foreign, err := startedForeignBaseline(baseline)
		want := kind == "judge_changed" || kind == "collection_changed"
		if err != nil || foreign != want {
			t.Fatalf("%s: foreign %v, %v; want %v", kind, foreign, err, want)
		}
	}
}

func TestOfflineStartedCutPredicate(t *testing.T) {
	for _, predicate := range []string{"stdout_contains", "stderr_contains", "stdout_bytes_at_most"} {
		_, s, _, _, b := startedFixture()
		key := startedKey([]any{}, []any{}, nil, "runbook", "book", "step")
		addStartedRun(b, key, "needle", 0)
		inv := oracleObject(oracleArray(b["invocations"])[1])
		run := oracleObject(inv["run"])
		stream := oracleObject(run["stdout"])
		if predicate == "stderr_contains" {
			run["stderr"] = stream
		}
		stream["cut"] = true
		value := any("needle")
		if predicate == "stdout_bytes_at_most" {
			value = json.Number("6")
		}
		pre := map[string]any{"predicate": predicate, "expected": map[string]any{"literal": value}}
		held, _, err := (startedOracle{subject: s}).authored(pre, key, run)
		if err != nil || held != (predicate == "stdout_bytes_at_most") {
			t.Fatalf("%s: held %v, %v", predicate, held, err)
		}
	}
}

func TestOfflineStartedPlantedCommands(t *testing.T) {
	// QP11/QO7: every listed command runs even if the first run leaks or fails.
	c, s, in, p, b := startedFixture()
	s["commands"] = append(oracleArray(s["commands"]), map[string]any{"words": []any{"second"}, "class": "safe", "writes": false, "changes_remote": false})
	b["invocations"] = []any{startedHelpRecording([]any{"--help"}, "Commands:\n  second  listed\n", 0), startedHelpRecording([]any{"second", "--help"}, "Usage: second\n", 0)}
	addStartedCheck(in, p, "secret", map[string]any{"probe": "planted_secret", "parameters": map[string]any{"commands": []any{
		map[string]any{"words": []any{}, "offline_args": []any{}, "env": map[string]any{}},
		map[string]any{"words": []any{"second"}, "offline_args": []any{}, "env": map[string]any{}},
	}}})
	first := startedKey([]any{}, []any{}, nil, "planted", nil, nil)
	second := startedKey([]any{"second"}, []any{}, nil, "planted", nil, nil)
	addStartedRun(b, first, "leak", 1)
	inv := oracleObject(oracleArray(b["invocations"])[2])
	oracleObject(inv["run"])["leak_scan"] = map[string]any{"leaks": []any{"stdout"}}
	got, err := OfflineStartedCalls(c, s, in, p, b)
	if err != nil {
		t.Fatal(err)
	}
	discovery, err := OfflineDiscoveryCalls(c, s, b)
	if err != nil {
		t.Fatal(err)
	}
	if err := CompareOfflineStartedCalls(append(discovery, first, second), got); err != nil {
		t.Fatal(err)
	}
}
