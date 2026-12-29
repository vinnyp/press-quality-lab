package record

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QS1, QS6: a version 1.5 author can already declare a probe opt-out.
func TestVersion15OptOutAction(t *testing.T) {
	context := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: "ordinary_run_failed"}}}}
	_, old, ok := probeAction(Object{"subject_file_version": "1.4"}, context, "a")
	if !ok || !strings.Contains(old, "opt it out") {
		t.Fatal(old)
	}
	_, got, ok := probeAction(Object{"subject_file_version": "1.5"}, context, "a")
	if !ok || got != old {
		t.Fatalf("got %q want %q", got, old)
	}
}
