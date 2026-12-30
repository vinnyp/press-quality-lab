package grade

import (
	"io"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// QL9, QL59: absence of live refuses both modes at the same first row as
// version 1.0, before a relay, subject, replay reader or preflight is started.
func TestVersion15MissingLive(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			o, d, r := frontFixture(t)
			raw, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, fault := subject.Parse(raw)
			if fault != nil {
				t.Fatal(fault)
			}
			s["subject_file_version"] = "1.5"
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			// Positive twin: version 1.5 with live reaches the stated plan.
			frontPlan(t, o, d)
			delete(s, "live")
			if _, fault := subject.Parse(strictjson.Write(s)); fault != nil {
				t.Fatal(fault)
			}
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			o.Mode, o.PlanOnly, o.ReplayFrom = mode, false, "set"
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				t.Fatal("preflight started")
				return "", nil, nil
			}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				t.Fatal("live source started")
				return nil, nil, nil
			}
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				t.Fatal("offline source started")
				return nil, nil, nil
			}
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) { t.Fatal("replay read"); return nil, nil }
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QL9", "live_declarations_missing")
			refusal := subjectObject(r.Report()["refusal"])
			if refusal["rule"] != "QL9" || refusal["cause"] != "live_declarations_missing" || r.Report()["live"] != nil {
				t.Fatal(r.Report())
			}
		})
	}
}

// QS1, QL9: an offline grade accepts version 1.5 without live and collects.
func TestVersion15OfflineGrade(t *testing.T) {
	o, d, saved := fixture(t)
	s, fault := subject.Parse([]byte(validSubject))
	if fault != nil {
		t.Fatal(fault)
	}
	s["subject_file_version"] = "1.5"
	if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
		t.Fatal(err)
	}
	original := d.Source
	started := 0
	d.Source = func(p Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
		started++
		return original(p, w)
	}
	code, err := Run(o, d, io.Discard)
	if err != nil || code == 2 || code == 70 || started != 1 || len(subjectArray(subjectObject(saved.JudgeInput)["evidence"])) == 0 {
		t.Fatalf("code %d error %v starts %d", code, err, started)
	}
}
