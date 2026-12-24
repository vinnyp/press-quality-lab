//go:build scripted

package main_test

import (
	"bytes"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// Constants are the steering 1.0 case-018 values for its version 1.2 file.
const compatibleCondition = "34e347f4c01a717e0a91ac5acadba31893947e393354f9d9f6bedfbf0cffc4b0"
const compatibleCheck = "a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8"

func TestSteeringStoredTrialCompatibility(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{15}, 0, false)
	s := steeringRead(t, f.path)
	for _, version := range []string{"1.2", "1.3"} {
		s["subject_file_version"] = version
		if _, e := subject.Parse(strictjson.Write(s)); e != nil {
			t.Fatal(e)
		}
		snapshot, e := grade.ReadSteeringSnapshot(f.trials, f.path, s, nil, []string{"steering"})
		if e != nil {
			t.Fatal(e)
		}
		if len(snapshot.Prompts) != 1 || snapshot.Prompts[0].Condition != compatibleCondition || len(snapshot.Pools) != 1 || snapshot.Pools[0].CheckID != compatibleCheck || snapshot.Pools[0].Condition != compatibleCondition || len(snapshot.Pools[0].Observations) != 15 {
			t.Fatalf("stored pool changed for %s: %+v", version, snapshot)
		}
	}
	steeringWrite(t, f.path, s)
	code, out, _, _ := f.run(t, "5.78", true)
	if code != 0 {
		t.Fatalf("stored trials did not count: %d %s", code, out)
	}
	launches, e := f.trials.Launches(f.path)
	if e != nil {
		t.Fatal(e)
	}
	if len(launches) != 16 || launches[15].Observation == nil || launches[15].Observation.Index != 15 || launches[15].Observation.Condition != compatibleCondition || launches[15].Observation.CheckID != compatibleCheck {
		t.Fatalf("pool not resumed: %+v", launches)
	}
	frozen, e := f.trials.ReadFrozen(f.path, 0)
	if e != nil {
		t.Fatal(e)
	}
	served := steeringJSON(t, frozen.Served)
	tool := liveObject(liveArray(served["tools"])[0])
	hints := liveObject(tool["annotations"])
	hints["destructiveHint"] = false // Correct the destructive tool's listed hint only.
	frozen.Digest, e = jcs.Digest(served)
	if e != nil {
		t.Fatal(e)
	}
	frozen.Served = strictjson.Write(served)
	if e = f.trials.WriteFrozen(f.path, store.FrozenList{Digest: frozen.Digest, Recorded: frozen.Recorded, Served: frozen.Served}); e != nil {
		t.Fatal(e)
	}
	snapshot, e := grade.ReadSteeringSnapshot(f.trials, f.path, s, nil, []string{"steering"})
	if e != nil {
		t.Fatal(e)
	}
	if snapshot.Prompts[0].Condition == "" || snapshot.Prompts[0].Condition == compatibleCondition {
		t.Fatal("corrected hint reused old pool")
	}
	_, doc := f.approve(t, "5.78")
	prompt := liveObject(liveArray(liveObject(doc["steering"])["prompts"])[0])
	if prompt["condition"] != snapshot.Prompts[0].Condition || prompt["scored"] != strictjson.Number("0") || prompt["scored_remaining"] != strictjson.Number("16") {
		t.Fatalf("plan reused old pool: %v", prompt)
	}
	member := liveObject(doc["steering"])
	if member["expected"] != "1.6" || member["worst_case"] != "121.38" {
		t.Fatalf("new pool not priced: %v", member)
	}
}

func TestSteeringVersion13FirstTrialAndRefusals(t *testing.T) {
	engine := walkingBinary(t)
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	f := newSteeringRunFixture(t, engine, binary, []int{0}, 0, false)
	s := steeringRead(t, f.path)
	s["subject_file_version"] = "1.3"
	steeringWrite(t, f.path, s)
	code, out, _, _ := f.run(t, "5.78", true)
	if code != 4 {
		t.Fatalf("first trial: %d %s", code, out)
	}
	launches, e := f.trials.Launches(f.path)
	if e != nil {
		t.Fatal(e)
	}
	if len(launches) != 1 || launches[0].Observation == nil || launches[0].Observation.Index != 0 {
		t.Fatalf("no first trial: %+v", launches)
	}
	for _, kind := range []string{"excluded", "destructive"} {
		for _, mode := range []string{"offline", "live", "replay"} {
			t.Run(kind+"_"+mode, func(t *testing.T) {
				current := steeringJSON(t, strictjson.Write(s))
				tools := liveArray(liveObject(liveObject(current["live"])["mcp"])["tools"])
				if kind == "excluded" {
					liveObject(tools[0])["must_not_run"] = "requires personal input"
				} else {
					liveObject(tools[2])["destructive"] = true
				}
				steeringWrite(t, f.path, current)
				args := []string{"grade", f.path, "--mode", mode}
				if mode == "live" {
					args = append(append([]string{}, f.args...), "--steering-cap", "5.78")
				}
				if mode == "replay" {
					args = append(args, "--replay-from", "unused")
				}
				code, out, diag := walkingProcess(t, engine, args...)
				if code != 2 || !bytes.Contains(append(out, diag...), []byte("QS2")) {
					t.Fatalf("refusal: %d %s %s", code, out, diag)
				}
				after, e := f.trials.Launches(f.path)
				if e != nil {
					t.Fatal(e)
				}
				if len(after) != 1 {
					t.Fatalf("refusal ran trial: %d", len(after))
				}
			})
		}
	}
}
