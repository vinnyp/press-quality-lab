package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"os"
	"reflect"
	"strings"
	"testing"
)

// QE24: an earlier file version is told to move to the version that allows an opt-out.
func TestOptOutVersionAction(t *testing.T) {
	context := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: "ordinary_run_failed"}}}}
	_, got, ok := probeAction(Object{"subject_file_version": "1.2"}, context, "a")
	want := "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids. Move the subject file to version 1.5, which allows the opt-out."
	if !ok || got != want {
		t.Fatalf("got %q", got)
	}
}

// QE13: a legacy kill cause cannot authorize an offline network reason.
func TestConfinedKillAction(t *testing.T) {
	assertOfflineNetworkRejected(t, ActionContext{Flagged: true, InvocationCauses: map[string]Cause{"a": ConfinedKill}})
}

// QE24: every generated cause's action and reason match the current table.
func TestCurrentCauseTable(t *testing.T) {
	data, err := os.ReadFile("../../docs/specs/conformance/collection-contract.md")
	if err != nil {
		t.Fatal(err)
	}
	section := strings.Split(strings.Split(string(data), "| Cause | Reason | Rule | Next action |")[1], "Two next actions")[0]
	want := map[string]LiveAction{}
	for _, line := range strings.Split(section, "\n") {
		cols := strings.Split(strings.TrimSpace(line), "|")
		if len(cols) == 6 && strings.HasPrefix(strings.TrimSpace(cols[1]), "`") {
			want[strings.Trim(strings.TrimSpace(cols[1]), "`")] = LiveAction{Reason: strings.Trim(strings.TrimSpace(cols[2]), "`"), Action: strings.TrimSpace(cols[4])}
		}
	}
	if len(want) != 20 || !reflect.DeepEqual(OfflineActions(), want) {
		t.Fatalf("cause table: got %v want %v", OfflineActions(), want)
	}
	for cause, cell := range want {
		ctx := ActionContext{ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: cause}}}, ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "refusal"}}}}
		_, action, ok := refusalAction(ctx, "a")
		if ok {
			expected := cell.Action
			if cause == "stream_cut" {
				expected = "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check."
			}
			if action != expected {
				t.Fatalf("%s: %s", cause, action)
			}
		}
	}
}
