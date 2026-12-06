package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"strings"
)

func keyLeakResult(f *observe.KeyLeakFacts, level int) Result {
	if f == nil {
		return Result{Outcome: NotObserved, Reason: "input_missing", Cause: "no_read_proof", Level: level}
	}
	if f.ScanBound {
		return Result{Outcome: NotObserved, Reason: "harness_fault", Cause: "scan_bound", Level: level}
	}
	if len(f.Short) > 0 {
		return Result{Outcome: NotObserved, Reason: "input_missing", Cause: "key_short", Level: level}
	}
	read := map[string]bool{}
	for _, r := range f.Reads {
		if r.State == "supplied" && (r.Class == "answered" || r.Class == "remote-refused" || r.Class == "remote-failed" && r.Status > 0) {
			read[r.Env] = true
		}
	}
	if len(f.SecretEnvs) == 0 {
		return Result{Outcome: NotObserved, Reason: "input_missing", Cause: "no_read_proof", Level: level}
	}
	var missing []string
	for _, env := range f.SecretEnvs {
		if !read[env] {
			missing = append(missing, env)
		}
	}
	if len(missing) > 0 {
		return Result{Outcome: NotObserved, Reason: "input_missing", Cause: "no_read_proof", MissingRead: strings.Join(missing, ","), Level: level}
	}
	return Result{Outcome: "held", Level: level}
}
