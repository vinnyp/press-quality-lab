//go:build scripted

package main_test

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringTeardownOrdinaryStopProcess(t *testing.T) {
	t.Setenv("PQL_TEST_STOP_ORDINARY", "1")
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	engine := walkingBinary(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := suitebuild.CompileTest(root, "cmd/pql", "scripted", engine, nil); err != nil {
		t.Fatal(err)
	}
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	args, _ := f.approve(t, "5.78")
	args = append(args, "--json")
	code, out, diag := walkingProcess(t, engine, args...)
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") {
		t.Fatalf("trial was not scored: code=%d out=%s diagnostics=%s", code, out, diag)
	}
	if bytes.Count(diag, []byte("pql: steering trial: synthetic ordinary stop failure\n")) != 1 {
		t.Fatalf("missing or repeated diagnostic: %s", diag)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation == nil {
		t.Fatalf("trial not stored: %+v", launches)
	}
	o := launches[0].Observation
	if o.End != "result" || o.ErroredRow != nil || o.Outcome != "held" || o.CostReported == nil || *o.CostReported != "0.1" || o.CostCharged != "0.1" {
		t.Fatalf("stop changed trial: %+v", o)
	}
}
func TestSteeringTeardownCredentialStopProcess(t *testing.T) {
	t.Setenv("PQL_TEST_STOP_CREDENTIAL", "1")
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	engine := walkingBinary(t)
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err := suitebuild.CompileTest(root, "cmd/pql", "scripted", engine, nil); err != nil {
		t.Fatal(err)
	}
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	args, _ := f.approve(t, "5.78")
	args = append(args, "--json")
	code, out, diag := walkingProcess(t, engine, args...)
	if code != 4 || steeringJSON(t, out)["exit_code"] != strictjson.Number("4") {
		t.Fatalf("trial was not scored: code=%d", code)
	}
	if bytes.Count(diag, []byte("pql: steering trial: error text withheld: it holds the Claude credential\n")) != 1 {
		t.Fatal("missing or repeated withheld diagnostic")
	}
	if bytes.Contains(out, []byte("synthetic-Claude-credential")) || bytes.Contains(diag, []byte("synthetic-Claude-credential")) {
		t.Fatal("credential escaped to process output")
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation == nil {
		t.Fatalf("trial not stored: %+v", launches)
	}
	o := launches[0].Observation
	if o.End != "result" || o.ErroredRow != nil || o.Outcome != "held" || o.CostReported == nil || *o.CostReported != "0.1" || o.CostCharged != "0.1" {
		t.Fatalf("stop changed trial: %+v", o)
	}
}
