//go:build scripted

package grade

import (
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"io"
	"os"
	"path/filepath"
	"testing"
)

// QE1, QE2, QR22: current entries remain complete; a 1.4 offline baseline
// is refused, while TestBaseline20LegacyCompare keeps live/replay comparison.
func TestBaseline14Comparison(t *testing.T) {
	o, d, root := scriptedAnchorFixture(t)
	code, err := Run(o, d, io.Discard)
	if err != nil || code != 0 {
		t.Fatal(code, err)
	}
	path, err := filepath.EvalSymlinks(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	baseline, err := store.ReadBaseline(root, path)
	if err != nil {
		t.Fatal(err)
	}
	if baseline["baseline_version"] != "2.0" || baseline["spec_version"] != "2.0" {
		t.Fatal("written version", baseline["baseline_version"], baseline["spec_version"])
	}
	baselinePath := filepath.Join(t.TempDir(), "baseline.json")
	if err := os.WriteFile(baselinePath, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	o.Baseline, o.Anchor = baselinePath, false
	var saved store.Record
	d.Write = func(r store.Record) error { saved = r; return nil }
	code, err = Run(o, d, io.Discard)
	if err != nil || code != 0 {
		t.Fatal(code, err)
	}
	input := subjectObject(saved.JudgeInput)
	if !strictjson.EqualJSON(input["baseline"], baseline["baseline"]) {
		t.Fatal("baseline changed")
	}
	checks := subjectArray(subjectObject(saved.JudgeOutput)["checks"])
	entries := subjectArray(subjectObject(baseline["baseline"])["entries"])
	if len(entries) == 0 {
		t.Fatal("empty baseline")
	}
	for _, value := range entries {
		id := subjectObject(value)["check_id"]
		found := false
		for _, value := range checks {
			check := subjectObject(value)
			if check["id"] == id {
				found = true
				if check["result"] != "held_crediting" && check["result"] != "held_non_crediting" {
					t.Fatal(check)
				}
			}
		}
		if !found {
			t.Fatal("missing baseline check", id)
		}
	}
	checkLegacyOfflineBaseline(t, o, d, baseline, "1.4")
}
