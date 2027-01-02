package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"testing"
)

// QO6 gives an unended group precedence over the leader's end.
func TestSeededComputationGroupLeft(t *testing.T) {
	for _, row := range []struct {
		name string
		end  observe.End
	}{
		{"Clean", observe.End{}},
		{"EngineSignal", observe.End{Signal: 9, EngineKilled: true}},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := computedCheck("stdout_json_equals", nil)
			e.Discovery = &Discovery{}
			if got := level6(ch, passing(), e); got != (Result{}) {
				t.Fatalf("control: %+v", got)
			}
			e.Invocations[0].Run.End = row.end
			e.Invocations[0].Run.GroupLeft = true
			got := level6(ch, passing(), e)
			if got.Outcome != NotObserved || got.Reason != "harness_fault" {
				t.Fatalf("QO6 computation group left: outcome=%s reason=%s", got.Outcome, got.Reason)
			}
		})
	}
}
