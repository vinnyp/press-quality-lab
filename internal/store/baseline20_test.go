package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE4, QL4, QR5: a new live baseline round trips beside a legacy baseline;
// selection follows timestamps within the lane rather than format version.
func TestBaseline20LiveLane(t *testing.T) {
	raw, err := os.ReadFile("../../docs/specs/conformance-collection-1.5/cases/case-468/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	old, rule := ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	root := filepath.Join(t.TempDir(), "store")
	st, err := New(root)
	if err != nil {
		t.Fatal(err)
	}
	subject := "/synthetic/subject.json"
	publish := func(doc object) {
		t.Helper()
		doc["subject_file_path"] = subject
		if _, rule := ParseBaseline(strictjson.Write(doc)); rule != "" {
			t.Fatal(rule)
		}
		prepared, err := st.PrepareBaseline(subject, strictjson.Write(doc))
		if err != nil {
			t.Fatal(err)
		}
		if used, err := prepared.Publish(); err != nil || !used {
			t.Fatal(used, err)
		}
	}
	old["created_at"] = "2026-12-28T00:00:00Z"
	publish(old)
	old["baseline_version"], old["spec_version"] = "2.0", "2.0"
	old["created_at"] = "2026-12-29T00:00:00Z"
	publish(old)
	got, err := ReadBaselineLane(root, subject, "live")
	if err != nil || got["baseline_version"] != "2.0" {
		t.Fatal(got, err)
	}
	for _, v := range []string{"1.2", "1.3", "1.4", "1.5"} {
		old["baseline_version"], old["spec_version"] = v, v
		old["created_at"] = "2026-12-30T00:00:00Z"
		publish(old)
		got, err := ReadBaselineLane(root, subject, "live")
		if err != nil || !strictjson.EqualJSON(got["baseline"], old["baseline"]) {
			t.Fatal(got, err)
		}
	}
	// A malformed current standing remains a reader error.
	old["baseline_version"], old["spec_version"] = "2.0", "2.0"
	obj(old["standings"])[strings.Repeat("f", 64)] = object{"standing": "none", "grade_id": strings.Repeat("b", 32), "recording_digest": nil}
	if _, rule := ParseBaseline(strictjson.Write(old)); rule != "QE4" {
		t.Fatal(rule)
	}
}
