package decide

import (
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestRound3EngineEndedComputation(t *testing.T) {
	for _, precondition := range []bool{false, true} {
		for _, row := range []struct {
			name   string
			end    observe.End
			timing observe.LiveTiming
			failed bool
		}{
			{"natural cleanup", observe.End{EngineKilled: true}, observe.LiveTiming{Budget: time.Second}, false},
			{"budget TERM trapped", observe.End{EngineKilled: true}, observe.LiveTiming{Budget: time.Second, OverBudget: true}, true},
			{"ceiling TERM trapped", observe.End{EngineKilled: true}, observe.LiveTiming{Budget: time.Second, AtCeiling: true}, true},
			{"SIGTERM name", observe.End{SignalName: "SIGTERM"}, observe.LiveTiming{Budget: time.Second}, true},
		} {
			t.Run(row.name+map[bool]string{true: " precondition", false: " expected"}[precondition], func(t *testing.T) {
				comp := plan.Object{"argv": plan.Array{"/bin/synthetic"}, "captures": plan.Array{}}
				expected := plan.Object{"computation": comp}
				value := any("ok")
				if precondition {
					expected = plan.Object{"literal": "ok", "precondition": plan.Object{"computation": comp}}
					value = true
				}
				ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"expected": expected, "predicate": "stdout_equals"}}
				e := Evidence{Invocations: []observe.Invocation{{Key: observe.Key{"computation": plan.Array{"/bin/synthetic"}}, Run: observe.Run{End: row.end, Live: &observe.LiveFacts{Timing: row.timing}, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: value}}}}}}
				want := Result{}
				if row.failed {
					want = Result{Outcome: NotObserved, Reason: "computation_failed", Level: 6}
				}
				if got := level6(ch, observe.Controls{}, e); !reflect.DeepEqual(got, want) {
					t.Fatalf("got %+v want %+v", got, want)
				}
			})
		}
	}
}

func TestRound3EngineEndedInvocation(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	for _, stop := range []observe.LiveTiming{
		{Budget: time.Second, OverBudget: true, Elapsed: time.Second, Deadline: 2 * time.Second},
		{Budget: time.Second, AtCeiling: true, Elapsed: time.Second, Deadline: 2 * time.Second},
	} {
		// A final relay snapshot extended the deadline after the engine sent TERM.
		r := observe.Run{End: observe.End{EngineKilled: true}, Live: &observe.LiveFacts{Timing: stop}}
		want := Result{Outcome: NotObserved, Reason: "harness_fault", Level: 7}
		if got := InvocationOutcome(ch, observe.Controls{}, r); got != want {
			t.Fatalf("got %+v want %+v", got, want)
		}
	}
}

func TestRound3LiveFactFaults(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"probe": "bare", "parameters": plan.Object{}}}
	positive := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
	if got := InvocationOutcome(ch, observe.Controls{}, positive); got != (Result{}) {
		t.Fatal(got)
	}
	for _, row := range []struct {
		name      string
		budget    time.Duration
		exchanges []observe.Exchange
		cause     string
	}{
		{"zero budget", 0, nil, "live invocation budget is not positive"},
		{"negative budget", -time.Second, nil, "live invocation budget is not positive"},
		{"refusal class", time.Second, []observe.Exchange{{Refusal: "discovery_request", Class: "answered"}}, "refusal record carries an exchange class"},
	} {
		t.Run(row.name, func(t *testing.T) {
			defer func() {
				fault, ok := recover().(*plan.Fault)
				if !ok || fault.Rule != "QL8" || fault.Cause != row.cause {
					t.Fatalf("fault %+v", fault)
				}
			}()
			r := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: row.budget}, Exchanges: row.exchanges}}
			InvocationOutcome(ch, observe.Controls{}, r)
		})
	}
}

func TestRound3CutAfterExit(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "byte_bound", "earlier": plan.Array{}, "parameters": plan.Object{"bound": strictjson.Number("1")}, "expected": nil}, Keys: []plan.Object{{}}}
	r := observe.Run{OutputCutAfterExit: true, StdoutCut: true, StdoutSeen: 2, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
	want := Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
	if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Run: r}}}); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

// TODO U13: cover MayServe retaining probe for MCP forced_budget dependencies.
func TestRound3ServingDependencies(t *testing.T) {
	for _, field := range []string{"personal_args", "source_field", "sync"} {
		t.Run(field, func(t *testing.T) {
			family := "bare"
			if field == "source_field" {
				family = "source_label"
			}
			if field == "sync" {
				family = "sync"
			}
			live := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array(nil)}}}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false}}, "runbooks": plan.Array{}, "live": live}, Preimage: plan.Object{"family": family, "probe": "run"}}
			key := plan.Object{"words": plan.Array{}}
			if err := MayServe(ch, key, nil); err != nil {
				t.Fatal(err)
			}
			live[field] = plan.Object{"placeholder": "Supply value."}
			var fault *plan.Fault
			if err := MayServe(ch, key, nil); !errors.As(err, &fault) || fault.Rule != "QS5" || fault.Cause != "placeholder live invocation" {
				t.Fatalf("fault %v", err)
			}
		})
	}
}

func TestRound3ToolDoesNotResolveCLIKey(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array(nil), "class": "safe"}}, "runbooks": plan.Array{}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array(nil), "per_grade_arg": plan.Object{"flag": "--run"}}}, "runbooks": plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"call": plan.Object{"words": plan.Array(nil)}}}}}}}, Preimage: plan.Object{}}
	key := plan.Object{"runbook": "book", "words": plan.Array{"--run={PER_GRADE}"}}
	if err := MayPlanServe(ch, key, nil); err != nil {
		t.Fatal(err)
	}
	object(array(object(ch.Subject["live"])["runbooks"])[0])["steps"] = plan.Array{plan.Object{"call": plan.Object{"tool": "synthetic"}}}
	var fault *plan.Fault
	if err := MayPlanServe(ch, key, nil); !errors.As(err, &fault) || fault.Rule != "QA7" || fault.Cause != "unresolved runbook key" {
		t.Fatalf("fault %v", err)
	}
}

func TestRound4ComputationFactFaults(t *testing.T) {
	comp := plan.Object{"argv": plan.Array{"/bin/synthetic"}, "captures": plan.Array{}}
	ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"expected": plan.Object{"computation": comp}, "predicate": "stdout_equals"}}
	for _, row := range []struct {
		name  string
		live  *observe.LiveFacts
		cause string
	}{
		{"positive", &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}, ""},
		{"nil", nil, "live invocation lacks final facts"},
		{"zero budget", &observe.LiveFacts{}, "live invocation budget is not positive"},
		{"refusal class", &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Refusal: "discovery_request", Class: "answered"}}}, "refusal record carries an exchange class"},
	} {
		t.Run(row.name, func(t *testing.T) {
			defer func() {
				got := recover()
				if row.cause == "" {
					if got != nil {
						t.Fatalf("unexpected fault %v", got)
					}
					return
				}
				fault, ok := got.(*plan.Fault)
				if !ok || fault.Rule != "QL8" || fault.Cause != row.cause {
					t.Fatalf("fault %+v", got)
				}
			}()
			e := Evidence{Invocations: []observe.Invocation{{Key: observe.Key{"computation": plan.Array{"/bin/synthetic"}}, Run: observe.Run{Live: row.live, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: "ok"}}}}}}
			if got := level6(ch, observe.Controls{}, e); got != (Result{}) {
				t.Fatal(got)
			}
		})
	}
}

func TestRound4DiscoveryEngineEnded(t *testing.T) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"declared_count": strictjson.Number("0")}, Preimage: plan.Object{"family": "discovery", "probe": nil, "earlier": plan.Array{}, "expected": nil}}
	for i, timing := range []observe.LiveTiming{
		{Budget: time.Second},
		{Budget: time.Second, OverBudget: true, Elapsed: time.Second, Deadline: 2 * time.Second},
	} {
		d := Discovery{Ran: true, Invocations: []observe.Invocation{{Run: observe.Run{End: observe.End{EngineKilled: true}, Live: &observe.LiveFacts{Timing: timing}}}}}
		if got := d.invocationResult(ch, observe.Controls{}); got != (Result{}) {
			t.Fatal(got)
		}
		if got := DiscoveryInvocation(ch, observe.Controls{}, d.Invocations[0].Run); got != (Result{}) {
			t.Fatal(got)
		}
		want := Result{Level: 8, Outcome: "held"}
		if i == 1 {
			want = Result{Level: 8, Outcome: NotObserved, Reason: "precondition_unmet"}
		}
		if got := Resolve(ch, observe.Controls{}, Evidence{Discovery: &d}); got != want {
			t.Fatal(got)
		}
	}
}
