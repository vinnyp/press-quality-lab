package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

// QE24: an earlier file version is told to move to the version that allows an opt-out.
func TestOptOutVersionAction(t *testing.T) {
	context := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Cause: "ordinary_run_failed"}}}}
	_, got, ok := probeAction(Object{"subject_file_version": "1.2"}, context, "a")
	want := "The command did not succeed without the made-up argument. Declare an offline setting that lets it succeed, or opt it out of the probe with a reason. An offline setting applies to every generated check of the command and changes their ids. Move the subject file to version 1.4, which allows the opt-out."
	if !ok || got != want {
		t.Fatalf("got %q", got)
	}
}

// QE12, QO3, QE24: a kill by the confinement names its cause, its possible
// causes and the log command; a flagged release and a probe each add a sentence.
func TestConfinedKillAction(t *testing.T) {
	const own = "Cause: confined_kill. The confinement ended the subject. Possible causes: a network request, another program it started, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no other program: a command that does cannot be measured here. The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == \"com.apple.sandbox.reporting\"'`."
	probe := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "unknown_flag"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable, Cause: "confined_kill"}}}}
	for _, row := range []struct {
		name, want string
		context    ActionContext
	}{
		{"authored", own, ActionContext{InvocationCauses: map[string]Cause{"a": ConfinedKill}}},
		{"flagged", own + " This release is not named and the kill may be the release's own.", ActionContext{Flagged: true, InvocationCauses: map[string]Cause{"a": ConfinedKill}}},
		{"probe", own + " Or opt the command out of this probe with a reason.", probe},
	} {
		t.Run(row.name, func(t *testing.T) {
			actions, _, _ := Interim(Object{"subject_file_version": "1.4"}, Object{"checks": Array{Object{"id": "a", "reason": "network_unverifiable"}}}, NewMasker(nil, nil), row.context)
			if len(actions) != 1 || object(actions[0])["cause"] != "confined_kill" || object(actions[0])["action"] != row.want {
				t.Fatalf("%#v", actions)
			}
		})
	}
}
