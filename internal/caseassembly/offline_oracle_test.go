//go:build scripted

package caseassembly

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"testing"
)

func TestOfflineOracleSourceRemainsSealed(t *testing.T) {
	root := kitpath.Resolve(".", ".")
	source := filepath.Join(root, kitpath.Certified, "cases", "case-001")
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
	source := filepath.Join(root, kitpath.Certified, "cases", "case-132")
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
