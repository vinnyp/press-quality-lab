package decide

import "testing"

// QO6 distinguishes an unended group from ordinary computation failure.
func TestSeededComputationGroupLeft(t *testing.T) {
	ch, e := computedCheck("stdout_json_equals", nil)
	e.Discovery = &Discovery{}
	if got := level6(ch, passing(), e); got != (Result{}) {
		t.Fatalf("control: %+v", got)
	}
	e.Invocations[0].Run.GroupLeft = true
	got := level6(ch, passing(), e)
	if got.Outcome != NotObserved || got.Reason != "harness_fault" {
		t.Fatalf("QO6 computation group left: outcome=%s reason=%s", got.Outcome, got.Reason)
	}
}
