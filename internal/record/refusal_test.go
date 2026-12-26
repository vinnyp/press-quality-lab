package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
	"testing"
)

// QE24: assertions below cover the rules named in the proof ledger.
func TestRefusalActions(t *testing.T) {
	for _, row := range []struct{ cause, reason, action string }{
		{"change_not_detectable", "harness_fault", "Rerun. If it repeats, report it with the stored record."},
		{"home_not_inspected", "harness_fault", "The refused call left an entry the engine could not read. Rerun; if it repeats, make the command leave readable files."},
		{"read_back_missing", "input_missing", "The unconfirmed call changed the store's bytes. Declare a read command that shows the data the delete removes."},
		{"read_back_unusable", "precondition_unmet", "Declare a read command that succeeds, prints the data, and prints the same each time."},
		{"refusal_not_shown", "precondition_unmet", "Check the declared call and text, or write an authored check. When the output passed 1 MiB, the text may lie in what was dropped."},
		{"flag_control_inconclusive", "precondition_unmet", "The CLI ignored a made-up flag, or its usage error shows the declared text. Declare text that only the refusal or the preview prints."},
		{"confirmation_not_shown", "precondition_unmet", "The confirmed call was not seen to act, or it printed the declared text too. Declare a dummy credential in the check's environment, a read command that shows what the delete removes, or text that only the refusal prints; or write an authored check."},
		{"preview_not_shown", "precondition_unmet", "Check the declared call and preview text. A command that refuses with an error code declares `text` instead. When the output passed 1 MiB, the text may lie in what was dropped."},
		{"removal_not_shown", "precondition_unmet", "The confirmed call was not seen to change what the read-back prints or to remove a seeded file, or it printed the preview too. Seed data it removes, and declare a read command that shows that data."},
		{"stream_cut", "harness_fault", "The command printed more than 1 MiB, so its error could not be read in full. Make its error shorter, or write an authored check."},
		{"confined_kill", "network_unverifiable", "Cause: confined_kill. The confinement ended the subject. Possible causes: a network request, another program it started, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no other program: a command that does cannot be measured here. The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == \"com.apple.sandbox.reporting\"'`. The command may have gone ahead without its confirmation."},
	} {
		t.Run(row.cause, func(t *testing.T) {
			ctx := ActionContext{ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "refusal"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(row.reason), Cause: row.cause}}}}
			actions, _, _ := Interim(Object{"subject_file_version": "1.3"}, Object{"checks": Array{Object{"id": "a", "reason": row.reason}}}, NewMasker(nil, nil), ctx)
			if len(actions) != 1 || object(actions[0])["cause"] != row.cause || object(actions[0])["action"] != row.action {
				t.Fatalf("%#v", actions)
			}
		})
	}
}

// QE8, QE9: assertions below cover the rules named in the proof ledger.
func TestRefusalTarget(t *testing.T) {
	var keys []Object
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		keys = append(keys, plan.RefusalKey(Array{"delete"}, Array{"delete"}, role, Object{"SYNTHETIC_MODE": "dummy"}))
	}
	ch := plan.Check{ID: "refusal", Required: Object{}, Preimage: Object{"probe": "refusal"}, Keys: keys}
	doc, _, err := Build(Input{Plan: plan.Plan{Checks: []plan.Check{ch}}, Results: map[string]Resolution{"refusal": {Result: decide.Result{Outcome: "held"}}}})
	if err != nil {
		t.Fatal(err)
	}
	evidence := object(array(doc["evidence"])[0])
	want := Array{Object{"kind": "invocation", "id": "refusal", "tier": "live"}}
	if !reflect.DeepEqual(evidence["targets"], want) || evidence["tier"] != "live" {
		t.Fatalf("evidence %#v", evidence)
	}
}

func TestRefusalFlaggedAction(t *testing.T) {
	ctx := ActionContext{Flagged: true, ProbeChecks: map[string]plan.Check{"a": {Preimage: Object{"probe": "refusal"}}}, ProbeResults: map[string]Resolution{"a": {Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.NetworkUnverifiable, Cause: "confined_kill"}}}}
	actions, _, _ := Interim(Object{"subject_file_version": "1.3"}, Object{"checks": Array{Object{"id": "a", "reason": "network_unverifiable"}}}, NewMasker(nil, nil), ctx)
	want := "Cause: confined_kill. The confinement ended the subject. Possible causes: a network request, another program it started, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no other program: a command that does cannot be measured here. The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == \"com.apple.sandbox.reporting\"'`. The command may have gone ahead without its confirmation. This release is not named and the kill may be the release's own."
	if len(actions) != 1 || object(actions[0])["action"] != want || object(actions[0])["cause"] != "confined_kill" {
		t.Fatalf("%#v", actions)
	}
}
