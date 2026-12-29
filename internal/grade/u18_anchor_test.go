package grade

import (
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU18DeletedReplayBaselineReport(t *testing.T) {
	o, d, r, set := wiringReplay(t)
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	baseline := replayWiringBaseline(t, canonical, "replay/"+set.Digest)
	o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
	if err = os.WriteFile(o.Baseline, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	removed := false
	d.ReplaySetRemoved = func(string) (bool, error) { return removed, nil }
	code, err := Run(o, d, io.Discard)
	if err != nil || code == 2 || code == 70 || r.Refusal != nil {
		t.Fatal("present set control", code, err, r.Report())
	}
	baseline["lane"] = "replay/" + strings.Repeat("b", 64)
	if err = os.WriteFile(o.Baseline, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL4", "baseline_other_set")
	removed = true
	code, err = Run(o, d, io.Discard)
	assertFailure(t, code, err, 2, "QL25", "baseline_set_gone")
	report := r.Report()
	if report["report_version"] != "5" || report["mode"] != "replay" || report["standing"] != "not_determined" || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": "QL25", "cause": "baseline_set_gone"}) {
		t.Fatal(report)
	}
}

func TestU18OfflineNamedReplayBaseline(t *testing.T) {
	o, d, saved := fixture(t)
	canonical, err := physicalSubjectPath(o.SubjectFile)
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Current) + "/cases/case-472/baseline.json")
	if err != nil {
		t.Fatal(err)
	}
	baseline, rule := store.ParseBaseline(raw)
	if rule != "" {
		t.Fatal(rule)
	}
	baseline["subject_file_path"] = canonical
	baseline["lane"] = "replay/" + strings.Repeat("b", 64)
	o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
	if err = os.WriteFile(o.Baseline, strictjson.Write(baseline), 0600); err != nil {
		t.Fatal(err)
	}
	d.ReplaySetRemoved = func(string) (bool, error) { t.Fatal("offline grade consulted replay registrations"); return false, nil }
	var out strings.Builder
	code, err := Run(o, d, &out)
	if err != nil || code == 2 || code == 70 || saved.Mode != "offline" || saved.JudgeOutput == nil {
		t.Fatal(code, err, out.String())
	}
	comparison := subjectObject(subjectObject(saved.JudgeOutput)["comparison"])
	if comparison["result"] != "not_measured" || comparison["rule"] != "R2" {
		t.Fatal(comparison)
	}
	entries := subjectArray(comparison["entries"])
	if len(entries) != len(subjectArray(subjectObject(baseline["baseline"])["entries"])) || len(entries) == 0 {
		t.Fatal(comparison)
	}
	for _, v := range entries {
		entry := subjectObject(v)
		if entry["class"] != "missing" || entry["rule"] != "E1" {
			t.Fatal(entry)
		}
	}
}
