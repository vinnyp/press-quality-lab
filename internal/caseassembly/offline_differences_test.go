//go:build scripted

package caseassembly

import (
	"encoding/json"
	"reflect"
	"testing"
)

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
