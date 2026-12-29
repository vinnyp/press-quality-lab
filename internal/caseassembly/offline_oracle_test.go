//go:build scripted

package caseassembly

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestOfflineOracleEdits(t *testing.T) {
	c := Case{ID: "renamed_case", Kind: "judge-checked", Expect: map[string]any{"exit_code": json.Number("4"), "judge_output": map[string]any{"exit_code": json.Number("4"), "rulebook_version": "1.1"}}}
	c.Input.Mode = "offline"
	baseline := map[string]any{"entries": []any{map[string]any{"check_id": "z", "rulebook_version": "1.0"}, map[string]any{"check_id": "a", "rulebook_version": "1.0"}}}
	input := map[string]any{"required": []any{}, "evidence": []any{}, "baseline": baseline}
	listing := OfflineDifferenceList{Cases: []OfflineDifferenceEntry{{ID: c.ID, Differences: []OfflineDifference{
		{Member: "/exit_code", Old: json.Number("4"), New: json.Number("0"), OldPresent: true, NewPresent: true},
		{Member: "/judge_output/exit_code", Old: json.Number("4"), New: json.Number("0"), OldPresent: true, NewPresent: true},
	}}}}
	got, completed, err := ApplyOfflineOracle(c, input, listing)
	if err != nil {
		t.Fatal(err)
	}
	if got.Expect["exit_code"] != json.Number("0") || oracleObject(got.Expect["judge_output"])["exit_code"] != json.Number("0") {
		t.Fatal("reviewed edits not applied", got.Expect)
	}
	if c.Expect["exit_code"] != json.Number("4") || oracleObject(c.Expect["judge_output"])["exit_code"] != json.Number("4") {
		t.Fatal("sealed oracle changed")
	}
	if !reflect.DeepEqual(completed["baseline"], baseline) || oracleObject(oracleArray(baseline["entries"])[0])["rulebook_version"] != "1.0" {
		t.Fatal("baseline input changed")
	}
	c.Expect["exit_code"] = json.Number("5")
	if _, _, err := ApplyOfflineOracle(c, input, listing); err == nil {
		t.Fatal("a changed old value was accepted")
	}
}

func TestOfflineOracleSourceRemainsSealed(t *testing.T) {
	root := kitpath.Resolve(".", ".")
	source := filepath.Join(root, kitpath.Offline, "cases", "case-001")
	var c Case
	if err := Read(filepath.Join(source, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(filepath.Join(source, c.Input.SubjectFile))
	if err != nil {
		t.Fatal(err)
	}
	completed, _, err := OfflineOracle(root, source, c)
	if err != nil {
		t.Fatal(err)
	}
	if oracleObject(completed.Expect["judge_output"])["rulebook_version"] != "1.1" || oracleObject(c.Expect["judge_output"])["rulebook_version"] != "1.0" {
		t.Fatal("expected completion mutated the original case")
	}
	after, err := os.ReadFile(filepath.Join(source, c.Input.SubjectFile))
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(before, after) {
		t.Fatal("sealed subject changed")
	}
}

// QR22: a reviewed pre-collection refusal has neither a judge document nor a
// collected record; narrower harnesses must not continue treating it as graded.
func TestOfflineOracleLegacyRefusal(t *testing.T) {
	root := kitpath.Resolve(".", ".")
	source := filepath.Join(root, kitpath.Offline, "cases", "case-132")
	var c Case
	if err := Read(filepath.Join(source, "case.json"), &c); err != nil {
		t.Fatal(err)
	}
	got, input, err := OfflineOracle(root, source, c)
	if err != nil || got.Kind != "derivation-only" || got.Expect["rule"] != "QR22" || input != nil || got.Expect["judge_output"] != nil {
		t.Fatal(got, input, err)
	}
	if c.Kind != "judge-checked" {
		t.Fatal("sealed kind changed")
	}
}
