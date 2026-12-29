//go:build scripted

package caseassembly

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
)

func differenceFixture() (OfflineDifferenceList, map[string]Case, string) {
	c := Case{ID: "case_renamed"}
	c.Input.Mode = "offline"
	c.Input.Scope = []string{"conformance"}
	d := OfflineDifference{Member: "/outcome", Old: "held", New: "not_observed", OldPresent: true, NewPresent: true, Rules: []string{"QP21"}}
	listing := OfflineDifferenceList{Cases: []OfflineDifferenceEntry{{ID: c.ID, Explanation: "The confirmed control did not act.", Differences: []OfflineDifference{d}}}}
	return listing, map[string]Case{c.ID: c}, "| QP20, QP21 | confirmation control |\n| QO5 | signals |"
}

func TestOfflineDifferenceValidation(t *testing.T) {
	for _, name := range []string{"held", "missing_id", "duplicate", "live", "replay", "steering", "no_rule", "unknown_rule", "two_rows", "no_explanation", "no_differences", "unchanged", "duplicate_member"} {
		t.Run(name, func(t *testing.T) {
			list, cases, changes := differenceFixture()
			if err := ValidateOfflineDifferences(list, cases, changes); err != nil {
				t.Fatal("positive control", err)
			}
			c := cases["case_renamed"]
			want := ""
			switch name {
			case "missing_id":
				delete(cases, c.ID)
				want = "does not exist"
			case "duplicate":
				list.Cases = append(list.Cases, list.Cases[0])
				want = "duplicate offline"
			case "live", "replay":
				c.Input.Mode = name
				cases[c.ID] = c
				want = "non-offline"
			case "steering":
				c.Input.Scope = append(c.Input.Scope, "steering")
				cases[c.ID] = c
				want = "non-offline"
			case "no_rule":
				list.Cases[0].Differences[0].Rules = nil
				want = "no single explaining rule row"
			case "unknown_rule":
				list.Cases[0].Differences[0].Rules = []string{"QP999"}
				want = "no single explaining rule row"
			case "two_rows":
				list.Cases[0].Differences[0].Rules = []string{"QP21", "QO5"}
				want = "no single explaining rule row"
			case "no_explanation":
				list.Cases[0].Explanation = ""
				want = "lacks explanation"
			case "no_differences":
				list.Cases[0].Differences = nil
				want = "lacks explanation"
			case "unchanged":
				list.Cases[0].Differences[0].New = "held"
				want = "unchanged member"
			case "duplicate_member":
				list.Cases[0].Differences = append(list.Cases[0].Differences, list.Cases[0].Differences[0])
				want = "repeated changed member"
			}
			err := ValidateOfflineDifferences(list, cases, changes)
			if want == "" {
				if err != nil {
					t.Fatal(err)
				}
			} else if err == nil || !strings.Contains(err.Error(), want) {
				t.Fatalf("got %v want %s", err, want)
			}
		})
	}
}

func TestOfflineDifferenceExactMatch(t *testing.T) {
	for _, name := range []string{"listed_exact", "unlisted_pass", "listed_pass", "unlisted_fail", "extra", "missing", "wrong_old", "wrong_new", "missing_member", "null_member"} {
		t.Run(name, func(t *testing.T) {
			list, _, _ := differenceFixture()
			id := "case_renamed"
			got := append([]OfflineDifference{}, list.Cases[0].Differences...)
			good := false
			switch name {
			case "listed_exact":
				good = true
			case "unlisted_pass":
				id = "other_case"
				got = nil
				good = true
			case "listed_pass":
				got = nil
			case "unlisted_fail":
				id = "other_case"
			case "extra":
				got = append(got, OfflineDifference{Member: "/another", New: "bad", NewPresent: true})
			case "missing":
				list.Cases[0].Differences = append(list.Cases[0].Differences, OfflineDifference{Member: "/another", New: "bad", NewPresent: true, Rules: []string{"QP21"}})
			case "wrong_old":
				got[0].Old = "not_held"
			case "wrong_new":
				got[0].New = "held"
			case "missing_member":
				got[0].NewPresent = false
			case "null_member":
				got[0].New = nil
			}
			err := CheckOfflineDifferences(list, id, got)
			if (err == nil) != good {
				t.Fatalf("comparison got %v; pass=%v", err, good)
			}
		})
	}
}

func TestOfflineDifferenceDocumentExactness(t *testing.T) {
	old := map[string]any{"number": json.Number("2"), "null": nil, "ordered": []any{"first", "second"}, "a/b": true}
	next := map[string]any{"number": json.Number("3"), "missing": nil, "ordered": []any{"second", "first"}, "a/b": false}
	want := []OfflineDifference{
		{Member: "/a~1b", Old: true, New: false, OldPresent: true, NewPresent: true},
		{Member: "/missing", New: nil, NewPresent: true},
		{Member: "/null", Old: nil, OldPresent: true},
		{Member: "/number", Old: json.Number("2"), New: json.Number("3"), OldPresent: true, NewPresent: true},
		{Member: "/ordered/0", Old: "first", New: "second", OldPresent: true, NewPresent: true},
		{Member: "/ordered/1", Old: "second", New: "first", OldPresent: true, NewPresent: true},
	}
	if got := OfflineDocumentDifferences(old, next); !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v want %#v", got, want)
	}
}

func TestOfflineComparisonProjection(t *testing.T) {
	for _, name := range []string{"held", "surface", "duplicate_evidence", "targets_object", "evidence_object", "rejected", "remote_cause", "extra_call"} {
		t.Run(name, func(t *testing.T) {
			c := Case{Kind: "judge-checked", Expect: map[string]any{"exit_code": json.Number("0")}}
			c.Input.Mode = "offline"
			input := map[string]any{"required": []any{map[string]any{"id": "check", "surface": true}}, "evidence": []any{map[string]any{"check_id": "check", "outcome": "held", "reason": nil, "failure_kind": nil, "target_size": nil, "precondition_observed": nil, "tier": "offline", "targets": []any{}}}}
			raw, err := json.Marshal(input)
			if err != nil {
				t.Fatal(err)
			}
			var got map[string]any
			if err := json.Unmarshal(raw, &got); err != nil {
				t.Fatal(err)
			}
			observation := OfflineObservation{Record: map[string]any{"judge_input": got, "judge_rejected": false}}
			switch name {
			case "surface":
				delete(oracleObject(oracleArray(got["required"])[0]), "surface")
			case "duplicate_evidence":
				got["evidence"] = append(oracleArray(got["evidence"]), oracleArray(got["evidence"])[0])
			case "targets_object":
				oracleObject(oracleArray(got["evidence"])[0])["targets"] = map[string]any{}
			case "evidence_object":
				got["evidence"] = map[string]any{}
			case "rejected":
				observation.Record["judge_rejected"] = true
			case "remote_cause":
				observation.Record["next_actions"] = []any{map[string]any{"check_id": "check", "cause": "remote_effect_unstated"}}
			case "extra_call":
				observation.Served = []any{map[string]any{"words": []any{"erase"}}}
			}
			expected, actual := OfflineComparisonDocuments(c, input, observation)
			differences := OfflineDocumentDifferences(expected, actual)
			if (len(differences) == 0) != (name == "held") {
				t.Fatalf("projection differences %#v", differences)
			}
		})
	}
}

func TestOfflineAdditionalInvocationWords(t *testing.T) {
	c := Case{Expect: map[string]any{"exit_code": json.Number("0")}}
	key := map[string]any{"words": []any{"records", "--help"}, "offline_args": []any{"--offline", "value"}}
	_, actual := OfflineComparisonDocuments(c, nil, OfflineObservation{Served: []any{key}})
	if !reflect.DeepEqual(actual["additional_invocations"], []any{key}) {
		t.Fatal("invocation words or offline arguments were reordered", actual["additional_invocations"])
	}
}

func TestOfflineDifferenceClauseRanges(t *testing.T) {
	for _, rule := range []string{"QP19", "QP20", "QP21", "QP22", "QP23", "QP021"} {
		t.Run(rule, func(t *testing.T) {
			list, cases, _ := differenceFixture()
			list.Cases[0].Differences[0].Rules = []string{rule}
			err := ValidateOfflineDifferences(list, cases, "| QP20 to QP22 | rule row |")
			valid := rule == "QP20" || rule == "QP21" || rule == "QP22"
			if (err == nil) != valid {
				t.Fatalf("range lookup %s: %v", rule, err)
			}
		})
	}
}
