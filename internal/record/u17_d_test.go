package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
	"testing"
	"time"
)

func u17DRecordFixture() (plan.Check, decide.Evidence) {
	sub := Object{"commands": Array{Object{"words": Array{"sync"}, "class": "safe", "writes": false}}, "live": Object{"origin": "https://upstream.invalid", "base_path": "/api", "commands": Array{Object{"words": Array{"sync"}, "needs_credential": true}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: sub, Keys: []plan.Object{{"runbook": "book", "step": "own"}}, Preimage: Object{"family": nil, "probe": nil, "predicate": "stdout_equals", "expected": Object{"literal": "ok"}, "invocation": Object{"words": Array{"sync"}}, "earlier": Array{}, "runbook": "book", "step": "own"}}
	run := observe.Run{Stdout: []byte("ok"), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
	return ch, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "own"}, Run: run}}}
}

// Literal QE12 cells keep this integration check independent of NextActions.
var u17DActions = map[decide.Reason]string{
	"placeholder_unfilled": "Fill each placeholder the scorecard names, and classify each discovered command the file does not declare.",
	"precondition_unmet":   "For a generated check: discovery did not find every declared command, or could not read the help; fix the declared list or the binary. Otherwise: seed the data the check needs to exist.",
	"earlier_step_failed":  "Fix the first step of the runbook that was not held.",
	"harness_fault":        "Rerun. If it repeats, report it with the stored record: the engine or the host failed, not the subject. When a stream was cut, the output passed the 1 MiB the engine keeps.",
	"computation_failed":   "Run the computation by hand on the pristine seed and make it print exactly one JSON value within its budget, without anything its confinement refuses.",
	"could_not_start":      "Check that the binary the subject file names is an executable for this machine.",
	"empty_target":         "Seed data the check can evaluate, or declare the bound, the exit codes or the free-of-writes command the probe needs.",
}

func u17DAction(reason decide.Reason) string {
	action, ok := u17DActions[reason]
	if !ok {
		panic("unexpected reason")
	}
	return action
}
func TestU17DNoCauseRecords(t *testing.T) {
	rows := []struct {
		name   string
		reason decide.Reason
		change func(*plan.Check, *decide.Evidence)
	}{
		{"Step4Class", "placeholder_unfilled", func(ch *plan.Check, _ *decide.Evidence) {
			object(array(ch.Subject["commands"])[0])["class"] = plan.Object{"placeholder": "Supply class"}
		}},
		{"Step5", "precondition_unmet", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["family"] = "bare"
			ch.Preimage["probe"] = "bare"
			e.Discovery = &decide.Discovery{Ran: true, Missing: true}
		}},
		{"Step6", "earlier_step_failed", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["earlier"] = plan.Array{"previous"}
			e.Earlier = map[string]decide.Result{"previous": {Outcome: "not_held"}}
			e.Membership = map[string]bool{"previous": true}
		}},
		{"Step7", "harness_fault", func(_ *plan.Check, e *decide.Evidence) { e.Invocations[0].Run = observe.Run{CopyChanged: true} }},
		{"Step9Computation", "computation_failed", func(ch *plan.Check, e *decide.Evidence) {
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
		}},
		{"Step9Capture", "harness_fault", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{"before"}}}
			inv := e.Invocations[0]
			inv.Key = observe.Key{"runbook": "book", "step": "before"}
			inv.Run.StdoutCut = true
			e.Captures = []observe.Invocation{inv}
		}},
		{"Step16", "could_not_start", func(_ *plan.Check, e *decide.Evidence) { e.Invocations[0].Run.Live.CouldNotStart = true }},
		{"Step20", "harness_fault", func(_ *plan.Check, e *decide.Evidence) {
			e.Invocations[0].Run.End = observe.End{EngineKilled: true, Signal: 9}
		}},
		{"Step21NoCommand", "empty_target", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["family"] = "byte_bound"
			ch.Preimage["invocation"] = nil
			ch.Keys = nil
			e.Invocations = nil
		}},
		{"Step25Cut", "harness_fault", func(_ *plan.Check, e *decide.Evidence) { e.Invocations[0].Run.StdoutCut = true }},
		{"Step25StoreEmpty", "empty_target", func(ch *plan.Check, _ *decide.Evidence) {
			ch.Preimage["family"] = "store_unchanged"
			ch.Preimage["store"] = nil
		}},

		{"Step21DiscoveryRequests", "precondition_unmet", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["family"] = "discovery"
			ch.Preimage["invocation"] = nil
			e.Invocations[0].Run.Live.Exchanges = nil
			e.Discovery = &decide.Discovery{Ran: true, RequestBound: true, Invocations: e.Invocations}
		}},
		{"Step21DiscoveryDepth", "precondition_unmet", func(ch *plan.Check, e *decide.Evidence) {
			ch.Preimage["family"] = "discovery"
			ch.Preimage["invocation"] = nil
			e.Invocations[0].Run.Live.Exchanges = nil
			e.Discovery = &decide.Discovery{Ran: true, DepthBound: true, Invocations: e.Invocations}
		}},
		{"Step25StoreControl", "harness_fault", func(ch *plan.Check, _ *decide.Evidence) {
			ch.Preimage["family"] = "store_unchanged"
			ch.Preimage["store"] = "data"
			ch.Seed = []plan.Entry{{Path: "data", Data: []byte("seed")}}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ch, e := u17DRecordFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			row.change(&ch, &e)
			got := decide.Resolve(ch, observe.Controls{}, e)
			if got.Outcome != decide.NotObserved || got.Reason != row.reason || got.Cause != "" || got.CauseExchange != "" {
				t.Fatalf("got %+v", got)
			}
			results := map[string]Resolution{"check": {Result: got}}
			if causes := LiveCauses(results); !reflect.DeepEqual(causes, Array{}) {
				t.Fatalf("unexpected causes %v", causes)
			}
			actions, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "check", "reason": string(got.Reason)}}}, NewMasker(nil, nil), ActionContext{LiveResults: results})
			want := Array{Object{"check_id": "check", "dimension": nil, "reason": string(row.reason), "action": u17DAction(row.reason), "cause": nil}}
			if !reflect.DeepEqual(actions, want) {
				t.Fatalf("got actions %v want %v", actions, want)
			}
		})
	}
}

func TestU17DPlaceholderAndOverrideRecords(t *testing.T) {
	for _, name := range []string{"MissingLiveEntry", "ClassAndLive", "Override"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17DRecordFixture()
			live := object(ch.Subject["live"])
			wantCause := ""
			if name == "Override" {
				live["personal_args"] = Object{"placeholder": "Supply arguments."}
			} else {
				live["commands"] = Array{}
				wantCause = "placeholder_unfilled"
				if name == "ClassAndLive" {
					object(array(ch.Subject["commands"])[0])["class"] = Object{"placeholder": "Supply class."}
					wantCause = ""
				}
			}
			got := decide.Resolve(ch, observe.Controls{}, e)
			if name == "Override" {
				if got.Outcome != "held" {
					t.Fatalf("override control %+v", got)
				}
				got = decide.FinalOverride(ch, got)
			}
			if got.Outcome != decide.NotObserved || got.Reason != "placeholder_unfilled" || got.Cause != wantCause {
				t.Fatalf("got %+v", got)
			}
			results := map[string]Resolution{"check": {Result: got}}
			wantCauses := Array{}
			wantAction := "Fill each placeholder the scorecard names, and classify each discovered command the file does not declare."
			if wantCause != "" {
				wantCauses = Array{Object{"check_id": "check", "cause": "placeholder_unfilled", "exchange": nil}}
				wantAction = "Fill each placeholder the scorecard names in the `live` section. For a declared command with no `live.commands` entry, give it one. For the bare-invocation probe of a file that does not declare the bare binary, declare the bare binary (QS6) and give it a `live.commands` entry."
			}
			if got := LiveCauses(results); !reflect.DeepEqual(got, wantCauses) {
				t.Fatal(got)
			}
			var wantStored any
			if wantCause != "" {
				wantStored = wantCause
			}
			actions, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "check", "reason": "placeholder_unfilled"}}}, NewMasker(nil, nil), ActionContext{LiveResults: results})
			if !reflect.DeepEqual(actions, Array{Object{"check_id": "check", "dimension": nil, "reason": "placeholder_unfilled", "action": wantAction, "cause": wantStored}}) {
				t.Fatal(actions)
			}
		})
	}
}
