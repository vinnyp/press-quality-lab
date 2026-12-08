package grade

import (
	"io"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestReplayRealHomeBeforeUnusableSet(t *testing.T) {
	for _, changed := range []bool{false, true} {
		name := "unchanged"
		if changed {
			name = "changed"
		}
		t.Run(name, func(t *testing.T) {
			o, d, r := frontFixture(t)
			o.Mode, o.PlanOnly, o.ReplayFrom = plan.ReplayMode, false, "set"
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) { return &ReplaySet{Unusable: "missing COMPLETE"}, nil }
			guard := &finalHomeGuard{}
			if changed {
				guard.paths = []string{"config/new"}
			}
			d.LiveGuard = func(subject.File) (LiveHomeGuard, error) { return guard, nil }
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				t.Fatal("unusable replay started subject")
				return nil, nil, nil
			}
			var saved store.Record
			d.Write = func(rec store.Record) error { saved = rec; return nil }
			code, err := Run(o, d, io.Discard)
			if err != nil || code == 70 || code == 2 {
				t.Fatalf("code %d: %v", code, err)
			}
			if guard.calls != 1 {
				t.Fatalf("home reads: %d", guard.calls)
			}
			evidence := subjectArray(subjectObject(saved.JudgeInput)["evidence"])
			if len(evidence) == 0 {
				t.Fatal("no checks")
			}
			reason, cause := "input_missing", "recording_unusable"
			if changed {
				reason, cause = "precondition_unmet", "real_home_changed"
			}
			for _, v := range evidence {
				e := subjectObject(v)
				if e["outcome"] != "not_observed" || e["reason"] != reason {
					t.Fatal(e)
				}
			}
			causes := subjectArray(r.Live["causes"])
			if len(causes) != len(evidence) {
				t.Fatalf("causes %d checks %d", len(causes), len(evidence))
			}
			for i, v := range causes {
				c := subjectObject(v)
				if c["cause"] != cause || c["check_id"] != subjectObject(evidence[i])["check_id"] {
					t.Fatal(c)
				}
			}
		})
	}
}
