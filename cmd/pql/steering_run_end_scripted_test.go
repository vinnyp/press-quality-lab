//go:build scripted

package main_test

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringRunUnconfirmedStopEndsRun(t *testing.T) {
	t.Setenv("PQL_TEST_STOP_UNCERTAIN", "1")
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
	code, out, report, _ := f.run(t, "100", true)
	if code != 70 || len(out) != 0 {
		t.Fatalf("unconfirmed stop called judge: code=%d out=%s report=%v", code, out, report)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation != nil || launches[0].Sent == nil || launches[0].Launch.Status != "launched" {
		t.Fatalf("unconfirmed stop lost orphan or started another trial: %+v", launches)
	}
}

func TestSteeringRunStorageInterruptWinsModelStop(t *testing.T) {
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
	script := steeringRead(t, f.script)
	launch := liveObject(liveArray(script["launches"])[0])
	message := liveObject(liveArray(launch["messages"])[0])
	message["model"] = "other-model"
	steeringWrite(t, f.script, script)
	f.args = append([]string{"-test.run=^TestSteeringStoreInterruptProcess$", "--"}, f.args...)
	code, out, report, _ := f.run(t, "100", true)
	member, ok := report["steering"].(strictjson.Object)
	if code != 70 || len(out) != 0 || !ok || member["stop"] != "interrupt" {
		t.Fatalf("storage interrupt lost: code=%d out=%s report=%v", code, out, report)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Observation == nil || launches[0].Sent == nil {
		t.Fatalf("trial not committed: %+v", launches)
	}
	o := launches[0].Observation
	if o.End != "result" || o.ErroredRow != nil || o.Outcome != "held" || o.CostReported == nil || *o.CostReported != "0.1" || o.CostCharged != "0.1" || len(o.Models) != 1 || o.Models[0] != "other-model" {
		t.Fatalf("storage interrupt rewrote finished trial: %+v", o)
	}
	// An interrupt publishes no judge record in the isolated home.
	err = filepath.WalkDir(os.Getenv("HOME"), func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if bytes.Contains(raw, []byte(`"judge_input"`)) {
			t.Errorf("interrupt published judge record")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
