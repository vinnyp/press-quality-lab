//go:build scripted

package main_test

import (
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func TestSteeringLoggedRunLateInterrupt(t *testing.T) {
	t.Setenv("PQL_TEST_LATE_INTERRUPT", "1")
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	engine := walkingBinary(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := suitebuild.CompileTest(root, "cmd/pql", "scripted", engine, nil); err != nil {
		t.Fatal(err)
	}
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	code, _, diag, _ := f.run(t, "5.78", true)
	if code != 70 {
		t.Fatalf("late interrupt exit=%d diagnostics=%s", code, diag)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation == nil {
		t.Fatalf("trial not stored: %+v", launches)
	}
	observation := launches[0].Observation
	if observation.End != "result" || observation.CostReported == nil || *observation.CostReported != "0.1" || observation.CostCharged != "0.1" || observation.ErroredRow == nil || *observation.ErroredRow != "operator_interrupt" {
		t.Fatalf("late interrupt rewrote stored result: %+v", observation)
	}
}
