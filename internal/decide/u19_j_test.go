package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU19ComparedRefusal(t *testing.T) {
	for _, name := range []string{"Refused", "Unattributed"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
			e.Invocations[0].Run.Stdout = []byte("ok")
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			before.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}
			cause := "relay_refused_request"
			if name == "Refused" {
				before.Run.Live.Exchanges = []observe.Exchange{{Refusal: "QL29"}}
			} else {
				before.Run.Live.Unattributed = true
				cause = "unattributed_exchange"
			}
			e.Captures = []observe.Invocation{before}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != cause {
				t.Fatalf("got %+v", got)
			}
			if _, step := liveInvocationDecisionFor(invocationCheck(ch, before), before, e); step != 10 {
				t.Fatalf("refusal at step %d", step)
			}
		})
	}
}

func TestU19ReadRefusal(t *testing.T) {
	for _, name := range []string{"Refused", "Unattributed", "RefusedSuccess", "UnattributedSuccess"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv}, "reads": plan.Array{"before"}}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			live := *before.Run.Live
			before.Run.Live = &live
			before.Run.Live.Exchanges = nil
			switch name {
			case "Refused", "RefusedSuccess":
				before.Run.Live.Exchanges = []observe.Exchange{{Refusal: "QL29"}}
			case "Unattributed", "UnattributedSuccess":
				before.Run.Live.Unattributed = true
			}
			e.Captures = []observe.Invocation{before}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
			if name == "RefusedSuccess" || name == "UnattributedSuccess" {
				e.Invocations[1].Run.End.Code = 0
				e.Invocations[1].Run.Details.Printed = &observe.PrintedValue{Value: "ok"}
				got := Resolve(ch, observe.Controls{}, e)
				if got.Outcome != "held" || got.Reason != "" || got.Cause != "" {
					t.Fatalf("got %+v", got)
				}
				return
			}
			got := level6(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Reason != "computation_failed" || got.Level != 6 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU19EqualCeiling(t *testing.T) {
	for _, name := range []string{"Answered", "Unmatched", "None"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = nil
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Deadline: time.Second, Ceiling: time.Second, Elapsed: time.Second, AtCeiling: true, OverBudget: true}
			f.Timing.Extended = name != "None"
			want, step := "calls_exceeded", 13
			reason := Reason("precondition_unmet")
			if name == "Unmatched" {
				ch.Mode = plan.ReplayMode
				f.Exchanges[0].Class = "unmatched"
				want = "remote_slow"
			} else if name == "None" {
				f.Exchanges = nil
				want, step = "host_slow", 16
				reason = "harness_fault"
			}
			got, at := liveInvocationDecision(ch, e.Invocations[0].Run, e)
			if got.Outcome != NotObserved || got.Reason != reason || got.Cause != want || at != step {
				t.Fatalf("got %+v step %d want %s step %d", got, at, want, step)
			}
		})
	}
}
