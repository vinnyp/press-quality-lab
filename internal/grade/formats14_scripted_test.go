//go:build scripted

package grade

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE1, QR5, QR17: assertions below cover the rules named in the proof ledger.
// QL6: earlier baseline entries retain their ids and held outcomes.
func TestPreviousBaselineComparison(t *testing.T) {
	o, d, root := scriptedAnchorFixture(t)
	code, err := Run(o, d, io.Discard)
	if err != nil || code != 0 {
		t.Fatal(code, err)
	}
	canonical, err := filepath.EvalSymlinks(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := store.ReadBaseline(root, canonical)
	if err != nil {
		t.Fatal(err)
	}
	if baseline["baseline_version"] != "1.4" || baseline["spec_version"] != "1.4" {
		t.Fatal("written baseline version", baseline["baseline_version"], baseline["spec_version"])
	}
	earlierProbeBaseline(baseline)
	baseline["baseline_version"], baseline["spec_version"] = "1.3", "1.3"
	path := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(path, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline = path
	o.Anchor = false
	var saved store.Record
	d.Write = func(r store.Record) error { saved = r; return nil }
	code, err = Run(o, d, io.Discard)
	if err != nil || code != 0 {
		t.Fatal(code, err)
	}
	input, ok := saved.JudgeInput.(strictjson.Object)
	if !ok {
		t.Fatal("no judge input")
	}
	if !strictjson.EqualJSON(input["baseline"], baseline["baseline"]) {
		t.Fatal("baseline did not reach judge")
	}
	output, ok := saved.JudgeOutput.(strictjson.Object)
	if !ok {
		t.Fatal("no judge output")
	}
	checks := subjectArray(output["checks"])
	entries := subjectArray(subjectObject(baseline["baseline"])["entries"])
	if len(entries) == 0 {
		t.Fatal("empty comparison")
	}
	for _, v := range entries {
		id := subjectObject(v)["check_id"]
		found := false
		for _, v := range checks {
			check := subjectObject(v)
			if check["id"] == id {
				found = true
				if check["result"] != "held_crediting" {
					t.Fatalf("common id %v: %v", id, check)
				}
			}
		}
		if !found {
			t.Fatalf("common id absent: %v", id)
		}
	}
}
