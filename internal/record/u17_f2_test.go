package record

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"testing"
)

func TestU17F2ActionAllocations(t *testing.T) {
	checks := Array{}
	results := map[string]Resolution{}
	for i := 0; i < 30; i++ {
		checks = append(checks, Object{"id": "a", "reason": "precondition_unmet"})
	}
	results["a"] = Resolution{Result: decide.Result{Cause: "remote_failed"}}
	output := Object{"checks": checks}
	baseline := testing.AllocsPerRun(10, func() { Interim(nil, output, nil) })
	live := testing.AllocsPerRun(10, func() { Interim(nil, output, nil, ActionContext{LiveResults: results}) })
	// One live table and sorting have constant overhead, independent of checks.
	if live-baseline > 20 {
		t.Fatalf("live action overhead %g allocations", live-baseline)
	}
}
