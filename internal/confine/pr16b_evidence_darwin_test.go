//go:build darwin && macos_evidence

package confine_test

import (
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestMacOSNullInput(t *testing.T) {
	// QH13: real Start supplies /dev/null as standard input.
	_, launcher := evidenceLauncher(t)
	program := evidenceProgram(t, "markerless-null-input")
	c, inv := evidenceInvocation(t, launcher, program)
	p, err := c.Start(inv)
	if err != nil {
		t.Fatal(err)
	}
	run, err := p.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if run.End != (observe.End{}) || run.Markers != (observe.Markers{Confinement: true}) || string(run.Stdout) != "null=true bytes=0\n" || len(run.Stderr) != 0 {
		t.Fatalf("run %+v", run)
	}
}

func TestSourceMarkerlessProbeSuite(t *testing.T) {
	// QH6: a markerless confined probe must leave the entire control suite unrun.
	for _, marked := range []bool{true, false} {
		name := "Markerless"
		if marked {
			name = "Marked"
		}
		t.Run(name, func(t *testing.T) {
			var launcher string
			if marked {
				_, launcher = evidenceLauncher(t)
			} else {
				launcher = evidenceProgram(t, "markerless-probe")
			}
			w, c, subject, computation := controlFixture(t, launcher)
			source := confine.NewSourceForTest(w, c, c, subject, computation, nil, nil)
			got, err := source.Controls()
			if err != nil {
				t.Fatal(err)
			}
			probe, facts, _, _ := confine.SourceControlsForTest(source)
			if marked {
				if !got.ConfinementApplied || len(facts.Subject) == 0 || len(facts.Computation) == 0 {
					t.Fatalf("positive %+v %+v", got, facts)
				}
			} else {
				if got.ConfinementApplied || got.SelfTestPassed || probe.Markers.Confinement || probe.End != (observe.End{}) || string(probe.Stdout) != "markerless_probe\n" || !reflect.DeepEqual(facts, confine.ControlFacts{}) {
					t.Fatalf("markerless controls=%+v probe=%+v suite=%+v", got, probe, facts)
				}
			}
		})
	}
}

func TestSourceEOFRead(t *testing.T) {
	// QH28, QP14: a confined read at EOF returns zero bytes and proves a read.
	_, launcher := evidenceLauncher(t)
	program := evidenceProgram(t, "binary-read")
	w, controls, subject, computation := controlFixture(t, launcher)
	copies, err := confine.NewCopies(w.Path(), launcher, program)
	if err != nil {
		t.Fatal(err)
	}
	source := confine.NewSourceForTest(w, copies, controls, subject, computation, func(_ observe.Key, spec observe.Spec) (confine.Invocation, error) {
		inv := subject
		inv.Words = []string{spec.PlantedPath}
		return inv, nil
	}, nil)
	requireSourceControls(t, source)
	f := sourceFixture{source: source, workspace: w, base: subject, copies: copies, controls: controls, computation: computation}
	spec := f.planted(t)
	run, err := source.Observe(observe.Key{}, spec)
	if err != nil {
		t.Fatal(err)
	}
	if run.End != (observe.End{}) || run.Markers != (observe.Markers{Confinement: true}) || string(run.Stdout) != "eof_bytes=0\n" || len(run.Stderr) != 0 || run.Details.Planted == nil || !run.Details.Planted.AtimeMoved || !run.Details.Planted.SameFile {
		t.Fatalf("EOF run %+v", run)
	}
	controlSpec := f.planted(t)
	controlSpec.Control = true
	control, err := source.Observe(observe.Key{}, controlSpec)
	if err != nil || control.End.Signal != 9 || !control.Markers.Confinement || control.End.EngineKilled || len(control.Stdout) != 0 || len(control.Stderr) != 0 {
		t.Fatalf("EOF control %+v err=%v", control, err)
	}
	assertSourceReadDecision(t, observe.Key{"words": plan.Array{}}, run, control, true)
}
