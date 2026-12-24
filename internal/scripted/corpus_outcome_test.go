package scripted

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

// QO7 and QP15 read the ordinary control before the argument probe's target.
func CheckArgumentDecision(t *testing.T, subject, pre plan.Object, keys []plan.Object, runs []observe.Run, controls observe.Controls, outcome, reason, failure string) {
	t.Helper()
	facts := decide.Evidence{Discovery: &decide.Discovery{}}
	for i, run := range runs {
		facts.Invocations = append(facts.Invocations, observe.Invocation{Key: keys[i], Run: run})
	}
	got := decide.Resolve(plan.Check{Subject: subject, Preimage: pre, Keys: keys}, controls, facts)
	if string(got.Outcome) != outcome || string(got.Reason) != reason || got.FailureKind != failure {
		t.Fatalf("QP15 control and target: got %+v; want outcome=%v reason=%v failure=%v", got, outcome, reason, failure)
	}
}
