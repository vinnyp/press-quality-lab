package scorecard

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QE24: each affected check shows exactly its own action once, including
// discovery, and command words reach the scorecard through the subject masker.
func TestOfflineCauseScorecard(t *testing.T) {
	doc := fixture()
	doc["mode"] = "offline"
	checks := array{
		object{"id": "check", "result": "unobserved", "reason": "precondition_unmet"},
		object{"id": "second", "result": "unobserved", "reason": "precondition_unmet"},
		object{"id": "discovery", "result": "unobserved", "reason": "input_missing"},
	}
	output(doc)["checks"] = checks
	obj(doc["judge_input"])["required"] = array{
		object{"id": "check", "dimension": "execution"},
		object{"id": "second", "dimension": "execution"},
		object{"id": "discovery", "dimension": "execution"},
	}
	output(doc)["dimensions"] = array{object{"dimension": "execution", "state": "INCOMPLETE", "reason": nil}}
	s := object{"subject_file_version": "1.5", "commands": array{object{"words": array{"synthetic-secret\n"}}}}
	ctx := record.ActionContext{HomePath: "data/store", OfflineChecks: map[string]record.OfflineCheck{
		"check":     {Result: decide.Result{Cause: "real_home_changed"}},
		"second":    {Result: decide.Result{Cause: "real_home_changed"}},
		"discovery": {Result: decide.Result{Cause: "remote_effect_unstated"}, Statements: []subject.CallStatement{{Statement: subject.Unstated, Command: array{"synthetic-secret\n"}}}},
	}}
	actions, _, _ := record.Interim(s, output(doc), record.NewMasker(nil, []string{"synthetic-secret"}), ctx)
	doc["next_actions"] = actions
	got := render(t, doc, nil)
	if strings.Count(got, "  cause: real_home_changed") != 2 || strings.Count(got, "  cause: remote_effect_unstated") != 1 || strings.Count(got, "next action:") != 3 || strings.Count(got, "Path relative to home: data/store.") != 2 || strings.Count(got, `Command ["****************\n"]`) != 1 || strings.Contains(got, "synthetic-secret") {
		t.Fatal(got)
	}
	for _, mode := range []string{"live", "replay"} {
		doc["mode"] = mode
		got = render(t, doc, nil)
		if strings.Contains(got, "  cause: real_home_changed") || strings.Contains(got, "  cause: remote_effect_unstated") {
			t.Fatal(got)
		}
	}
}
