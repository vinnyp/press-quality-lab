package collect

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestU19SharedCLIRun(t *testing.T) {
	for _, row := range []struct {
		name string
		mode plan.Mode
		once bool
		want int
	}{
		{"live_once", plan.LiveMode, true, 1}, {"replay_once", plan.ReplayMode, true, 1}, {"live_repeatable", plan.LiveMode, false, 2},
	} {
		t.Run(row.name, func(t *testing.T) {
			count := 0
			f := &homeFake{run: func(observe.Key, observe.Spec) (observe.Run, error) {
				count++
				return observe.Run{Stdout: []byte("supplied")}, nil
			}}
			ch := plan.Check{ID: "first", Mode: row.mode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"write"}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"write"}, "remote_effect": "writes", "remote_safe": "once"}}}}, Preimage: plan.Object{"family": "byte_bound", "invocation": plan.Object{"words": plan.Array{"write"}}}}
			if !row.once {
				discoveryObject(discoveryArray(discoveryObject(ch.Subject["live"])["commands"])[0])["remote_safe"] = true
			}
			second := ch
			second.ID = "second"
			s := newHomeSource(plan.Plan{Checks: []plan.Check{ch, second}}, f, Options{RunDirectory: t.TempDir()})
			defer func() {
				if err := s.close(); err != nil {
					t.Error(err)
				}
			}()
			k := observe.Key(plan.ProbeKey("byte_bound", nil, plan.Array{"write"}, 1))
			for _, id := range []string{"first", "second"} {
				r, err := s.Observe(k, observe.Spec{CheckID: id})
				if err != nil {
					t.Fatal(err)
				}
				if string(r.Stdout) != "supplied" {
					t.Fatal(r)
				}
			}
			if count != row.want {
				t.Fatalf("shared invocation ran %d times", count)
			}
		})
	}
}
