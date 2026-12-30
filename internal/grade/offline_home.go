package grade

import (
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
)

// OfflineHomeFacts carries QE27 inputs to record construction without adding
// any stored or printed member. Compared preserves subject-file order.
type OfflineHomeFacts struct {
	Compared              []string
	NothingCompared       bool
	LiveConfigPathsUnused bool
}

// applyOfflineHomeGuard implements step 2, after every subject and computation
// has ended. Unlike the live rule, even a confirmed leak is overridden.
func applyOfflineHomeGuard(checks []collect.Check, paths []string) string {
	if len(paths) == 0 {
		return ""
	}
	sort.Strings(paths)
	for i := range checks {
		ch := &checks[i]
		if ch.Plan.Remote.LeftOut {
			continue
		}
		ch.Result.Outcome = decide.NotObserved
		ch.Result.Reason = "precondition_unmet"
		ch.Result.Cause = "real_home_changed"
		ch.Result.Level = 1
		ch.Result.FailureKind = ""
		ch.Result.CauseExchange = ""
		ch.Result.ComparisonDetail = ""
	}
	return "Cause: real_home_changed. Path relative to home: " + paths[0] + ". Stop every other program that uses the tool's own data, check that the subject reads its data only under HOME, and grade again."
}
