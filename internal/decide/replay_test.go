package decide

import (
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestReplayExchangeDecisions(t *testing.T) {
	for _, row := range []struct {
		name                  string
		bound, fault, ceiling bool
		classes               []string
		cause                 string
		reason                Reason
		step                  int
	}{
		{"unmatched", false, false, false, []string{"unmatched"}, "not_recorded", "input_missing", 14},
		{"bound", true, false, false, []string{"answered", "unmatched"}, "exchange_bound", "harness_fault", 12},
		{"bound without response", true, false, false, []string{"remote-failed"}, "exchange_bound", "harness_fault", 12},
		{"foreign before bound", true, false, false, []string{"foreign"}, "foreign_credential", "precondition_unmet", 11},
		{"relay fault before bound", true, true, false, []string{"answered"}, "relay_fault", "harness_fault", 8},
		{"ceiling before unmatched", false, false, true, []string{"unmatched"}, "remote_slow", "precondition_unmet", 13},
	} {
		t.Run(row.name, func(t *testing.T) {
			facts := &observe.LiveFacts{ExchangeBound: row.bound, RelayFault: row.fault, Timing: observe.LiveTiming{Budget: time.Second}}
			if row.ceiling {
				facts.Timing.AtCeiling = true
				facts.Timing.Extended = true
				facts.Timing.Deadline = 2 * time.Second
				facts.Timing.Ceiling = 3 * time.Second
				facts.Timing.Elapsed = 3 * time.Second
			}
			for _, class := range row.classes {
				facts.Exchanges = append(facts.Exchanges, observe.Exchange{Class: class})
			}
			got, step := liveInvocationDecision(plan.Check{Mode: plan.LiveMode}, observe.Run{End: observe.End{Code: 9}, Live: facts}, Evidence{})
			want := Result{Outcome: "not_observed", Reason: row.reason, Cause: row.cause, Level: 7}
			if !reflect.DeepEqual(got, want) || step != row.step {
				t.Fatalf("got %+v step=%d want %+v step=%d", got, step, want, row.step)
			}
		})
	}
}

func TestReplayDerivedRefusal(t *testing.T) {
	facts := &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Class: "remote-refused", Cause: "derived_credential_refused", Position: 1, Ordinal: 1}}}
	got, step := liveInvocationDecision(plan.Check{}, observe.Run{Live: facts}, Evidence{})
	want := Result{Outcome: "not_observed", Reason: "precondition_unmet", Cause: "derived_credential_refused", Level: 7}
	if !reflect.DeepEqual(got, want) || step != 19 {
		t.Fatalf("got %+v step=%d", got, step)
	}
}

func TestReplayCallsPlaceholder(t *testing.T) {
	words := plan.Array{"get"}
	entry := plan.Object{"words": words, "calls": nil}
	ch := plan.Check{Mode: plan.ReplayMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": words}}, "live": plan.Object{"commands": plan.Array{entry}}}, Preimage: plan.Object{"family": nil, "earlier": plan.Array{}, "probe": nil, "invocation": plan.Object{"words": words}, "parameters": plan.Object{}}, Keys: []plan.Object{{"words": words}}}
	if got := BeforeInvocationsWithEvidence(ch, observe.Controls{}, Evidence{}); got.Level != 0 {
		t.Fatalf("filled control: %+v", got)
	}
	entry["calls"] = strictjson.Object{"placeholder": "Supply calls."}
	want := Result{Outcome: NotObserved, Reason: "placeholder_unfilled", Cause: "placeholder_unfilled", Level: 2}
	if got := BeforeInvocationsWithEvidence(ch, observe.Controls{}, Evidence{}); got != want {
		t.Fatalf("got %+v want %+v", got, want)
	}
}
