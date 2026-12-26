package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestOptOutVersionAction(t *testing.T) {
	context := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: "ordinary_run_failed"}}}}
	_, got, ok := probeAction(Object{"subject_file_version": "1.2"}, context, "a")
	want := "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids. Move the subject file to version 1.4, which allows the opt-out."
	if !ok || got != want {
		t.Fatalf("got %q", got)
	}
}
