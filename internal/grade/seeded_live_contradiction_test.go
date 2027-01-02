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

// QL8 retains QS14's file rejection in both grade modes, before collection.
func TestSeededLiveContradictionGrade(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			o, d, _ := frontFixture(t)
			data, err := os.ReadFile(o.SubjectFile)
			if err != nil {
				t.Fatal(err)
			}
			s, fault := subject.Parse(data)
			if fault != nil {
				t.Fatal(fault)
			}
			s["subject_file_version"] = "1.5"
			command := subjectObject(subjectArray(s["commands"])[0])
			command["changes_remote"] = false
			entry := strictjson.Object{"words": strictjson.Array{}, "remote_effect": "writes", "remote_safe": false, "local_writes": false, "calls": nil, "cost_per_call": "0", "needs_credential": false, "per_grade_arg": nil, "network_down": "fails", "fallback": strictjson.Array{}, "live_args": strictjson.Array{}, "store_only_args": nil, "prints_source": false, "volatile": strictjson.Object{"request": strictjson.Array{}, "response": strictjson.Array{}, "output": strictjson.Array{}}, "links": strictjson.Array{}, "end_marker": nil}
			subjectObject(s["live"])["commands"] = strictjson.Array{entry}
			// Show this fixture has no other parser fault before adding the contradiction.
			command["changes_remote"] = true
			if _, fault := subject.Parse(strictjson.Write(s)); fault != nil {
				t.Fatal(fault)
			}
			command["changes_remote"] = false
			if err := os.WriteFile(o.SubjectFile, strictjson.Write(s), 0600); err != nil {
				t.Fatal(err)
			}
			o.Mode, o.PlanOnly = mode, false
			d.LivePreflight = func(*throwaway.Workspace) (string, func() (bool, error), error) {
				t.Fatal("preflight after invalid file")
				return "", nil, nil
			}
			d.Source = func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
				t.Fatal("subject started after invalid file")
				return nil, nil, nil
			}
			d.LiveSource = func(Planned, *throwaway.Workspace, *record.Masker) (observe.LiveSource, func() error, error) {
				t.Fatal("relay or subject started after invalid file")
				return nil, nil, nil
			}
			d.ReadReplay = func(string, string, string) (*ReplaySet, error) {
				t.Fatal("recording read after invalid file")
				return nil, nil
			}
			code, err := Run(o, d, io.Discard)
			assertFailure(t, code, err, 2, "QS14", "invalid subject file")
		})
	}
}
