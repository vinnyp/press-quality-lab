package decide

import (
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aComputedExitReads(t *testing.T) {
	for _, name := range []string{"Ready", "MissingPrinted", "MissingPrinted4xx"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			argv := plan.Array{"/usr/bin/printf", "0"}
			ch.Preimage["predicate"] = "exit_code"
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}, "reads": plan.Array{"before", "own"}}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			if name == "MissingPrinted4xx" {
				facts := *before.Run.Live
				facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
				facts.Exchanges[0].Status = 404
				before.Run.Live = &facts
			}
			e.Captures = []observe.Invocation{before}
			computed := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
			if name == "Ready" {
				computed.Details.Printed = &observe.PrintedValue{Value: strictjson.Number("0")}
			}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: computed})
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Ready" {
				if got.Outcome != "held" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != NotObserved || got.Reason != "computation_failed" || got.Level != 6 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aReadReasonBeforeComputation(t *testing.T) {
	for _, row := range []struct {
		name, class, cause           string
		reads, precondition, retried bool
		want                         Result
	}{
		{"CoveredRead", "remote-failed", "", true, false, false, Result{}},
		{"CoveredPrecondition", "remote-failed", "", true, true, false, Result{}},
		{"ForeignRead", "foreign", "", true, false, false, Result{}},
		{"UnmatchedRead", "unmatched", "", true, false, false, Result{}},
		{"UnrelatedFailure", "remote-failed", "", false, false, false, Result{Outcome: NotObserved, Reason: "computation_failed", Level: 6}},
		{"AnsweredRetry", "remote-failed", "", true, false, true, Result{Outcome: NotObserved, Reason: "computation_failed", Level: 6}},
	} {
		t.Run(row.name, func(t *testing.T) {
			comp := plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{}}
			ex := plan.Object{"computation": comp, "reads": plan.Array{}}
			if row.reads {
				ex["reads"] = plan.Array{"before"}
			}
			if row.precondition {
				comp["reads"] = ex["reads"]
				ex = plan.Object{"literal": "value", "precondition": plan.Object{"computation": comp}}
			}
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"runbook": "book", "step": "own", "expected": ex, "predicate": "stdout_equals"}}
			xs := []observe.Exchange{{Position: 1, Ordinal: 1, Class: row.class}}
			if row.retried {
				xs = append(xs, observe.Exchange{Position: 1, Ordinal: 2, Class: "answered", Status: 200})
			}
			e := Evidence{Captures: []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "before"}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: xs}}}}, Invocations: []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "own", "computation": plan.Array{"compute"}}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}}}}
			if got := level6(ch, observe.Controls{}, e); !reflect.DeepEqual(got, row.want) {
				t.Fatalf("got %+v want %+v", got, row.want)
			}
			if row.want.Level == 0 {
				cause, reason := "remote_failed", Reason("precondition_unmet")
				if row.class == "foreign" {
					cause = "foreign_credential"
				}
				if row.class == "unmatched" {
					cause, reason = "not_recorded", "input_missing"
				}
				want := Result{Outcome: NotObserved, Reason: reason, Cause: cause, CauseExchange: `{"key":{"runbook":"book","step":"before"},"method":"","ordinal":1,"position":1}`, Level: 7}
				if got := liveLevel7(ch, observe.Controls{}, e); !reflect.DeepEqual(got, want) {
					t.Fatalf("deferred got %+v want %+v", got, want)
				}
			}
		})
	}
}
