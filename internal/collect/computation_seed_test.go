package collect

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QA4 checks even an unendable computation group or an observation error,
// before the collector decides whether that computation's output is usable.
func TestComputationSeedFaultPrecedesRunFailure(t *testing.T) {
	for _, ending := range []string{"group_left", "error"} {
		t.Run(ending, func(t *testing.T) {
			ch := loopCheck()
			ch["expected"] = plan.Object{"computation": loopComp("echo")}
			p := loopPlan(t, plan.Array{loopStep("first", ch), loopStep("last", loopCheck())})
			dir := t.TempDir()
			seed := filepath.Join(dir, "seed")
			if err := os.Mkdir(seed, 0700); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(seed, "value")
			if err := os.WriteFile(file, []byte("original"), 0600); err != nil {
				t.Fatal(err)
			}
			sub := p.Checks[0].Subject
			sub["seed"] = "seed"
			sub["declared_count"] = strictjson.Number("0")
			var err error
			p, err = plan.Build(plan.Input{Subject: sub, Seed: []plan.Entry{{Path: "value", Data: []byte("original")}}, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
			if err != nil {
				t.Fatal(err)
			}
			p.SubjectDirectory = dir
			callsAfter := 0
			computed := false
			src := &homeFake{controls: goodControls(), run: func(k observe.Key, _ observe.Spec) (observe.Run, error) {
				if computed {
					callsAfter++
				}
				if k["computation"] != nil {
					computed = true
					if err := os.WriteFile(file, []byte("changed"), 0600); err != nil {
						t.Fatal(err)
					}
					if ending == "error" {
						return observe.Run{}, errors.New("synthetic observation failure")
					}
					r := cleanLoopRun()
					r.GroupLeft = true
					return r, nil
				}
				return cleanLoopRun(), nil
			}}
			_, err = Collect(p, src, Options{RunDirectory: t.TempDir()})
			var fault *plan.Fault
			if !errors.As(err, &fault) || fault.Rule != "QA4" || !computed || callsAfter != 0 {
				t.Fatalf("computed=%t later=%d error=%v", computed, callsAfter, err)
			}
		})
	}
}
