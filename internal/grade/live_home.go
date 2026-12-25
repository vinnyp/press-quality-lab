package grade

import (
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// applyLiveHomeGuard runs after collection and transport teardown. QL42's
// confirmed key leak is the only decision that precedes the final home read.
func applyLiveHomeGuard(checks []collect.Check, guard LiveHomeGuard, live strictjson.Object) (string, error) {
	if guard == nil {
		return "", nil
	}
	paths, err := guard.Changes()
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		return "", nil
	}
	sort.Strings(paths)
	causes := strictjson.Array{}
	for i := range checks {
		ch := &checks[i]
		if decide.IsExclusionGap(ch.Plan) {
			continue
		}
		if ch.Plan.Preimage["family"] == "key_leak" && ch.Result.Outcome == "not_held" && ch.Result.FailureKind == "predicate" {
			continue
		}
		ch.Result = decide.Result{Rows: ch.Result.Rows, Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: "real_home_changed", Level: 1}
		causes = append(causes, strictjson.Object{"check_id": ch.Plan.ID, "cause": "real_home_changed", "exchange": nil})
	}
	sort.Slice(causes, func(i, j int) bool {
		return stringValue(subjectObject(causes[i])["check_id"]) < stringValue(subjectObject(causes[j])["check_id"])
	})
	live["causes"] = causes
	// Paths are scorecard detail only; QL40's cause schema holds no path field.
	// One changed path establishes QL22. Keep its scorecard detail within the
	// record schema's 4096-character action bound even for a deep config tree.
	path := []rune(paths[0])
	pathText := string(path)
	if len(path) > 3000 {
		pathText = string(path[:3000]) + " [path truncated]"
	}
	liveHomeActions := "Cause: real_home_changed. Paths relative to home: " + pathText + ". Stop every other user of the real subject during the grade, check that the subject finds its home, config and store only through HOME and the XDG variables, and grade again."
	return liveHomeActions, nil
}
