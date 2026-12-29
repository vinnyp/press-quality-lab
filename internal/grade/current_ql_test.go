package grade

import (
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/ruleset"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QL4: a named live/replay baseline is not foreign in an offline run. The
// reader passes its entries to the judge, even though offline ids differ.
func TestCurrentQLCrossLaneOffline(t *testing.T) {
	for _, lane := range []string{"live", "replay/" + strings.Repeat("a", 64)} {
		t.Run(strings.ReplaceAll(lane, "/", "_"), func(t *testing.T) {
			raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
			if err != nil {
				t.Fatal(err)
			}
			doc, rule := store.ParseBaseline(raw)
			if rule != "" {
				t.Fatal(rule)
			}
			doc["lane"] = lane
			if strings.HasPrefix(lane, "replay/") {
				for _, v := range subjectArray(subjectObject(doc["baseline"])["entries"]) {
					subjectObject(v)["tier"] = "replay"
				}
				for _, v := range subjectObject(doc["standings"]) {
					subjectObject(v)["grade_id"], subjectObject(v)["recording_digest"] = nil, nil
				}
			}
			current, err := ruleset.Current()
			if err != nil {
				t.Fatal(err)
			}
			if cause, err := foreignBaseline(doc, current); err != nil || cause != "" {
				t.Fatalf("cross lane foreign: %s %v", cause, err)
			}
			o, d, _ := fixture(t)
			o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
			if err = os.WriteFile(o.Baseline, strictjson.Write(doc), 0600); err != nil {
				t.Fatal(err)
			}
			called := false
			d.Judge = func(data []byte) ([]byte, int) {
				called = true
				v, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 100, NumberChars: 4096, ExponentDigits: 4}, nil)
				if !ok || !strictjson.EqualJSON(subjectObject(v)["baseline"], doc["baseline"]) {
					t.Fatal("baseline did not reach judge")
				}
				out, code := judge.Judge(data)
				result, ok := strictjson.Read(out, strictjson.Bounds{Bytes: len(out), Depth: 100, NumberChars: 4096, ExponentDigits: 4}, nil)
				if !ok || code == 2 || code == 70 {
					t.Fatalf("judge rejected cross-lane input: %d %s", code, out)
				}
				comparison := subjectObject(subjectObject(result)["comparison"])
				if comparison["result"] != "not_measured" || comparison["rule"] != "R2" {
					t.Fatalf("comparison outcome: %v", comparison)
				}
				entries := subjectArray(comparison["entries"])
				if len(entries) == 0 {
					t.Fatal("comparison missing")
				}
				for _, v := range entries {
					if subjectObject(v)["class"] != "missing" || subjectObject(v)["rule"] != "E1" {
						t.Fatalf("cross-lane comparison: %v", v)
					}
				}
				return out, code
			}
			_, err = Run(o, d, io.Discard)
			if !called {
				t.Fatalf("judge not reached: %v", err)
			}
		})
	}
}

// QL4: live/replay anchors retain every unmeasured standing verbatim.
func TestCurrentQLCarriedStanding(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-468/baseline.json")
		if err != nil {
			t.Fatal(err)
		}
		old, rule := store.ParseBaseline(raw)
		if rule != "" {
			t.Fatal(rule)
		}
		output := strictjson.Object{"anchor": strictjson.Object{"baseline": old["baseline"]}, "rulebook_version": "1.1", "checks": strictjson.Array{}}
		digest := strings.Repeat("a", 64)
		r := Result{Mode: mode, RecordingDigest: &digest}
		if mode == "replay" {
			old["lane"] = "replay/" + digest
			for _, v := range subjectArray(subjectObject(old["baseline"])["entries"]) {
				subjectObject(v)["tier"] = "replay"
			}
			for _, v := range subjectObject(old["standings"]) {
				subjectObject(v)["grade_id"], subjectObject(v)["recording_digest"] = nil, nil
			}
		}
		next, err := buildBaseline(old, plan.Plan{}, output, "/synthetic/subject.json", digest, time.Now(), r)
		if err != nil {
			t.Fatal(err)
		}
		if !reflect.DeepEqual(next["standings"], old["standings"]) {
			t.Fatalf("%s lost carried standings", mode)
		}
	}
}

// LS0: bytes published by steering 1.2 still populate the current pool. The
// fixture is restored as written, without rewriting it through today's writer.
func TestCurrentQLHistoricalSteering12(t *testing.T) {
	const fixture = "../../docs/specs/steering-collection-1.2/cases/case-018"
	raw, err := os.ReadFile(fixture + "/case.json")
	if err != nil {
		t.Fatal(err)
	}
	var historical struct {
		Steps []struct {
			Expect struct{ Store map[string]json.RawMessage }
		}
	}
	if err = json.Unmarshal(raw, &historical); err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "trials")
	if len(historical.Steps) == 0 || len(historical.Steps[0].Expect.Store) == 0 {
		t.Fatal("empty historical store")
	}
	for name, data := range historical.Steps[0].Expect.Store {
		if strings.HasSuffix(name, ".jsonl") {
			var lines []json.RawMessage
			if err = json.Unmarshal(data, &lines); err != nil {
				t.Fatal(err)
			}
			data = nil
			for _, line := range lines {
				data = append(append(data, line...), '\n')
			}
		}
		path := filepath.Join(root, filepath.FromSlash(name))
		if err = os.MkdirAll(filepath.Dir(path), 0700); err != nil {
			t.Fatal(err)
		}
		if err = os.WriteFile(path, data, 0600); err != nil {
			t.Fatal(err)
		}
	}
	raw, err = os.ReadFile(fixture + "/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	file, failure := subject.Parse(raw)
	if failure != nil {
		t.Fatal(failure)
	}
	trials, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	snapshot, err := ReadSteeringSnapshot(trials, "/synthetic/subject.json", file, nil, []string{"steering"})
	if err != nil {
		t.Fatal(err)
	}
	if len(snapshot.Prompts) != 1 || len(snapshot.Pools) != 1 || len(snapshot.Pools[0].Observations) != 16 || snapshot.NextLaunch != 17 {
		t.Fatalf("historical snapshot: %+v", snapshot)
	}
	var current []steering.Trial
	for _, pool := range snapshot.Pools {
		if pool.Condition == snapshot.Prompts[0].Condition {
			for _, observation := range pool.Observations {
				current = append(current, observation.Trial)
			}
		}
	}
	if got := steering.Count(current, 16, "scripted"); got.Remaining != 0 {
		t.Fatalf("historical pool no longer counts: %+v", got)
	}
}

// QL58 QL60: offline approval and foreign-baseline refusals use report 6, name
// their rule and cause, and carry the offline member without standings.
func TestCurrentQLRefusalReport(t *testing.T) {
	for _, reason := range []string{"approval_missing", "baseline_confined"} {
		t.Run(reason, func(t *testing.T) {
			o, d, _ := fixture(t)
			var r Result
			d.Result = &r
			rule := "QE26"
			if reason == "approval_missing" {
				d.OfflineApproval = func(Planned) error { return failure(2, "QE26", reason) }
			} else {
				rule = "QR22"
				o.Baseline = filepath.Join(t.TempDir(), "baseline.json")
				if err := os.WriteFile(o.Baseline, strictjson.Write(baselineFixture(t)), 0600); err != nil {
					t.Fatal(err)
				}
			}
			code, err := Run(o, d, io.Discard)
			if code != 2 || err == nil {
				t.Fatalf("%d %v", code, err)
			}
			report := r.Report()
			if report["report_version"] != "6" || report["mode"] != "offline" || report["live"] != nil || subjectObject(report["offline"]) == nil || !reflect.DeepEqual(report["refusal"], strictjson.Object{"rule": rule, "cause": reason}) {
				t.Fatal(report)
			}
			for _, key := range []string{"standing", "baseline_standing"} {
				if _, present := report[key]; present {
					t.Fatalf("offline %s", key)
				}
			}
		})
	}
}
