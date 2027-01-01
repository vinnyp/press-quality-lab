//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"testing"
)

func TestComparatorMutations(t *testing.T) {
	_, want, _, _ := fixture(t, "case-001")
	assertError(t, compareInput(clone(t, want), want), "")
	for _, field := range []string{"claimed_tier", "subject_facts"} {
		t.Run(field, func(t *testing.T) {
			got := clone(t, want)
			got[field] = "mutated"
			assertError(t, compareInput(got, want), "field "+field+" differs or is absent")
		})
	}

	for _, field := range []string{"check_id", "outcome", "reason", "failure_kind", "target_size", "precondition_observed", "tier"} {
		t.Run(field, func(t *testing.T) {
			got := clone(t, want)
			object(list(got["evidence"])[0])[field] = "mutated"
			expected := "field " + field + " differs or is absent"
			if field == "check_id" {
				expected = "missing evidence"
			}
			assertError(t, compareInput(got, want), expected)
		})
	}
	for _, field := range []string{"kind", "id", "tier"} {
		t.Run("target/"+field, func(t *testing.T) {
			got := clone(t, want)
			object(list(object(list(got["evidence"])[0])["targets"])[0])[field] = "mutated"
			assertError(t, compareInput(got, want), "target fields differ")
		})
	}
	for _, mutation := range []string{"required", "extra", "missing", "renamed", "absent-both", "target-absent-both", "duplicate"} {
		t.Run(mutation, func(t *testing.T) {
			got := clone(t, want)
			expected := clone(t, want)
			message := "evidence count differs or absent"
			switch mutation {
			case "required":
				got["required"] = []any{}
				message = "field required differs or is absent"
			case "extra":
				got["evidence"] = append(list(got["evidence"]), list(got["evidence"])[0])
			case "missing":
				got["evidence"] = list(got["evidence"])[1:]
			case "renamed":
				got["renamed"] = got["required"]
				delete(got, "required")
				message = "field required differs or is absent"
			case "absent-both":
				delete(object(list(got["evidence"])[0]), "reason")
				delete(object(list(expected["evidence"])[0]), "reason")
				message = "field reason differs or is absent"
			case "target-absent-both":
				delete(object(list(object(list(got["evidence"])[0])["targets"])[0]), "tier")
				delete(object(list(object(list(expected["evidence"])[0])["targets"])[0]), "tier")
				message = "target field tier absent"
			case "duplicate":
				list(got["evidence"])[1] = list(got["evidence"])[0]
				message = "missing or repeated check_id"
			}
			assertError(t, compareInput(got, expected), message)
		})
	}
	for _, variation := range []string{"evidence-order", "content", "top-level-lists"} {
		t.Run(variation, func(t *testing.T) {
			got := clone(t, want)
			switch variation {
			case "evidence-order":
				a := list(got["evidence"])
				a[0], a[len(a)-1] = a[len(a)-1], a[0]
			case "content":
				e := object(list(got["evidence"])[0])
				e["expected"] = "collector choice"
				e["observed"] = nil
			case "top-level-lists":
				for k, v := range got {
					if a, ok := v.([]any); ok && k != "evidence" && len(a) > 1 {
						a[0], a[len(a)-1] = a[len(a)-1], a[0]
					}
				}
			}
			assertError(t, compareInput(got, want), "")
		})
	}
	// Duplicate list elements are not collapsed into sets.
	assertError(t, sameFields(map[string]any{"scope": []any{"a", "a"}}, map[string]any{"scope": []any{"a", "b"}}, []string{"scope"}), "field scope differs or is absent")
}

func TestPythonControls(t *testing.T) {
	cmd := exec.Command("python3", "-I", "-B", "../../scripts/test_corpus_controls.py")
	cmd.Env = append(os.Environ(), "PYTHONDONTWRITEBYTECODE=1")
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("Python controls: %v\n%s", err, out)
	}
}

func TestOfflineSurfaceExactComparison(t *testing.T) {
	_, want, _, _ := fixture(t, "case-001")
	for _, name := range []string{"missing", "extra"} {
		t.Run(name, func(t *testing.T) {
			got := clone(t, want)
			changed := false
			for _, value := range list(got["required"]) {
				check := object(value)
				if name == "missing" && check["surface"] == true {
					delete(check, "surface")
					changed = true
					break
				}
				if name == "extra" && check["surface"] == nil {
					check["surface"] = true
					changed = true
					break
				}
			}
			if !changed {
				t.Fatal("fixture does not exercise mark mutation")
			}
			assertError(t, compareInput(got, want), "field required differs or is absent")
		})
	}
}

func TestRecordOutputAndExports(t *testing.T) {
	assertError(t, exportCopies(t.TempDir(), "case-001", map[string]any{}, nil), "")
	dir := t.TempDir()
	record := map[string]any{"record_version": "fixture"}
	baseline := map[string]any{"baseline_version": "fixture"}
	assertError(t, exportCopies(dir, "case-001", record, baseline), "")
	for suffix, want := range map[string]map[string]any{".record.json": record, ".baseline.json": baseline} {
		path := filepath.Join(dir, "case-001"+suffix)
		var got map[string]any
		read(t, path, &got)
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("export %s: %v want %v", suffix, got, want)
		}
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0600 {
			t.Fatalf("export mode %v", info.Mode())
		}
	}
	assertError(t, exportCopies(dir, "case-001", nil, baseline), "missing export .record.json")
	assertError(t, exportCopies("relative", "case-001", record, baseline), "copy directory must be absolute")
	// A deleted stored file is a reading failure, before any comparison can pass.
	path := filepath.Join(t.TempDir(), "deleted.record.json")
	if err := os.WriteFile(path, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := caseassembly.Read(path, &got); err == nil {
		t.Fatal("deleted record accepted")
	}
}

func TestIndependentReaders(t *testing.T) {
	path := filepath.Join(t.TempDir(), "number.json")
	if err := os.WriteFile(path, []byte(`{"n":9007199254740993}`), 0600); err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	read(t, path, &m)
	if !reflect.DeepEqual(m["n"], json.Number("9007199254740993")) {
		t.Fatalf("number lost: %v", m)
	}
	if err := caseassembly.Read(filepath.Join(t.TempDir(), "case.json"), &m); err == nil {
		t.Fatal("empty case directory accepted")
	}
}

func TestInputExtraField(t *testing.T) {
	_, want, _, _ := fixture(t, "case-001")
	got := clone(t, want)
	got["extra"] = nil
	assertError(t, compareInput(got, want), "input field set differs")
}

func TestRatchetControls(t *testing.T) {
	for _, row := range []struct {
		pending bool
		failure error
		message string
	}{
		{true, errors.New("not built"), ""}, {false, nil, ""}, {true, nil, "pending case passed; remove it from pending"}, {false, errors.New("not built"), "required case failed: not built"},
	} {
		assertError(t, ratchet(row.pending, row.failure), row.message)
	}
}
