//go:build necessity_test

package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"testing"
)

func TestRecorderCutPrerequisite(t *testing.T) {
	for _, cut := range []bool{false, true} {
		comp := loopComp("echo")
		comp["captures"] = plan.Array{"first"}
		middle := loopCheck()
		middle["expected"] = plan.Object{"computation": comp}
		p := loopPlan(t, plan.Array{loopStep("first", loopCheck()), loopStep("middle", middle), loopStep("last", loopCheck())})
		calls := 0
		f := &homeFake{controls: goodControls(), run: func(k observe.Key, _ observe.Spec) (observe.Run, error) {
			if k["computation"] != nil {
				calls++
			}
			r := cleanLoopRun()
			if k["step"] == "first" {
				r.StdoutCut = cut
			}
			return r, nil
		}}
		ch := p.Checks[len(p.Checks)-1]
		runs, err := Serve(p, f, ch, ch.Keys[0], Options{RunDirectory: t.TempDir()})
		want := 1
		if cut {
			want = 0
		}
		if err != nil || calls != want || len(runs) != 3+want {
			t.Fatalf("cut=%v calls=%d runs=%d err=%v", cut, calls, len(runs), err)
		}
	}
}
