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

// QE1, QR22: common entries retain their ids and held outcomes in a current
// baseline; the old offline format is refused and an anchor ignores it.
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
	if baseline["baseline_version"] != "2.0" || baseline["spec_version"] != "2.0" {
		t.Fatal("written baseline version", baseline["baseline_version"], baseline["spec_version"])
	}
	earlierProbeBaseline(baseline)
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
	checkLegacyOfflineBaseline(t, o, d, baseline, "1.3")
}

// QR22: an old offline baseline is refused by a grade and ignored by an
// anchor. TestBaseline20LegacyCompare keeps its comparison in live and replay.
func checkLegacyOfflineBaseline(t *testing.T, o Options, d Dependencies, baseline strictjson.Object, version string) {
	t.Helper()
	baseline["baseline_version"], baseline["spec_version"] = version, version
	delete(baseline, "rules")
	standings := strictjson.Object{}
	for _, value := range subjectArray(subjectObject(baseline["baseline"])["entries"]) {
		standings[stringValue(subjectObject(value)["check_id"])] = strictjson.Object{"standing": "flagged", "os_version": nil, "os_build": nil, "arch": nil, "promotions": strictjson.Array{}}
	}
	baseline["standings"] = standings
	if _, rule := store.ParseBaseline(strictjson.Write(baseline)); rule != "" {
		t.Fatal("legacy fixture", rule)
	}
	o.Baseline = filepath.Join(t.TempDir(), "legacy.json")
	if err := os.WriteFile(o.Baseline, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	o.Anchor = false
	var saved store.Record
	d.Write = func(r store.Record) error { saved = r; return nil }
	code, err := Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QR22", "baseline_confined")
	if saved.JudgeInput != nil {
		t.Fatal("foreign baseline collected")
	}
	o.Anchor = true
	var result Result
	d.Result = &result
	code, err = Run(o, d, io.Discard)
	if code != 0 || err != nil {
		t.Fatal(code, err)
	}
	input := subjectObject(saved.JudgeInput)
	if saved.JudgeInput == nil || input["baseline"] != nil || result.ForeignBaseline != "baseline_confined" {
		t.Fatal("foreign baseline not ignored", input, result)
	}
}
