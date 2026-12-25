//go:build scripted

package main_test

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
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
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	code, _, diag, _ := f.run(t, "5.78", true)
	member, ok := diag["steering"].(strictjson.Object)
	if !ok || member["stop"] != "interrupt" {
		t.Fatalf("stop=%v", diag)
	}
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
	if observation.End != "result" || observation.CostReported == nil || *observation.CostReported != "0.1" || observation.CostCharged != "0.1" || observation.ErroredRow != nil {
		t.Fatalf("late interrupt rewrote stored result: %+v", observation)
	}
}

func TestSteeringLoggedRunLaunchFailureWinsStop(t *testing.T) {
	t.Setenv("PQL_TEST_LAUNCH_PRECEDENCE", "1")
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
	_, out, diag, _ := f.run(t, "5.78", true)
	member, ok := diag["steering"].(strictjson.Object)
	if !ok || member["stop"] != "launch_failed" || member["launch_failures"] != strictjson.Number("1") {
		t.Fatalf("launch failure lost to model stop: %s %s", out, diag)
	}
	launches, err := f.trials.Launches(f.path)
	if err != nil {
		t.Fatal(err)
	}
	if len(launches) != 1 || launches[0].Launch.Status != "launch_failed" || launches[0].Launch.Row == nil || *launches[0].Launch.Row != "launch_isolation" || launches[0].Observation != nil {
		t.Fatalf("launch failure not stored: %+v", launches)
	}
}

func TestSteeringLoggedRunChangedListFailure(t *testing.T) {
	t.Setenv("PQL_TEST_CHANGED_LIST_FAILURE", "1")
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
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false, "case-016", "subject-2.json")
	f.args = append([]string{"-test.run=^TestSteeringDescriptionProcess$", "--"}, f.args...)
	before, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil {
		t.Fatal(err)
	}
	_, out, diag, _ := f.run(t, "100", true)
	member, ok := diag["steering"].(strictjson.Object)
	if !ok || member["stop"] != "launch_failed" {
		t.Fatalf("stop: %s %v", out, diag)
	}
	after, err := f.trials.ReadFrozen(f.path, 0)
	if err != nil || after.Digest == before.Digest {
		t.Fatalf("new frozen list: %+v %v", after, err)
	}
	recorded := loggedRunStoredSteering(t, "launch_failed")
	frozen, ok := recorded["frozen"].(strictjson.Object)
	if !ok || frozen["after"] != after.Digest {
		t.Fatalf("frozen after: %v", recorded)
	}
	// The next plan computes conditions from the newly stored list.
	f.run(t, "0", true)
	freshSteering := loggedRunStoredSteering(t, "cap_reached")
	oldPrompts, ok := recorded["prompts"].(strictjson.Array)
	if !ok || len(oldPrompts) == 0 {
		t.Fatalf("missing recorded prompts: %v", recorded)
	}
	newPrompts, ok := freshSteering["prompts"].(strictjson.Array)
	if !ok || len(newPrompts) != len(oldPrompts) {
		t.Fatalf("fresh prompts: %v", freshSteering)
	}
	for i, raw := range oldPrompts {
		old, ok := raw.(strictjson.Object)
		if !ok {
			t.Fatal("invalid recorded prompt")
		}
		next, ok := newPrompts[i].(strictjson.Object)
		if !ok {
			t.Fatal("invalid fresh prompt")
		}
		if !reflect.DeepEqual(old["condition"], next["condition"]) {
			t.Fatalf("stale condition: %v want %v", old["condition"], next["condition"])
		}
	}
}

func loggedRunStoredSteering(t *testing.T, kind string) strictjson.Object {
	t.Helper()
	var found strictjson.Object
	err := filepath.WalkDir(os.Getenv("HOME"), func(path string, d os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if d.IsDir() || filepath.Ext(path) != ".json" {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		var envelope map[string]json.RawMessage
		if json.Unmarshal(raw, &envelope) != nil || envelope["judge_input"] == nil || envelope["steering"] == nil {
			return nil
		}
		doc := steeringJSON(t, raw)
		member, ok := doc["steering"].(strictjson.Object)
		if !ok {
			return nil
		}
		stop, ok := member["stop"].(strictjson.Object)
		if ok && stop["kind"] == kind {
			found = member
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if found == nil {
		t.Fatalf("no stored steering for %s", kind)
	}
	return found
}
