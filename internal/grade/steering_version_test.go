package grade_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// LS0, LS11: the path move retains released collection settings and condition bytes.
func TestSteeringVersionPairing(t *testing.T) {
	if kitpath.Current != "docs/specs/conformance" || kitpath.Steering != "docs/specs/steering" {
		t.Fatal("steering path move changed released collection settings")
	}
	raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	file, parseErr := subject.Parse(raw)
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/synthetic/subject.json"
	if err := trials.WriteFrozen(path, store.FrozenList{Digest: "served", Served: json.RawMessage(`{"tools":[]}`)}); err != nil {
		t.Fatal(err)
	}
	snapshot, err := grade.ReadSteeringSnapshot(trials, path, file, nil, []string{"steering"})
	if err != nil {
		t.Fatal(err)
	}
	// Computed before this change from git archive 7a0e6e2b, using that
	// revision's Texts, Profile, FramingDigest and Condition.Digest for the
	// subject above with served digest "served" and an empty forwarded set.
	const expected = "a481f6c21b15fc7d0fbd1045bd2bcb6377a48b95d0516f3a25d1da403e8b734f"
	if len(snapshot.Prompts) != 1 || snapshot.Prompts[0].Condition != expected {
		t.Fatalf("version/revision condition: %+v want %s", snapshot.Prompts, expected)
	}
}

// LS41, LS42: decimal expectations are worked out independently of pricing code.
func TestSteeringNewModelPlannedCosts(t *testing.T) {
	for _, row := range []struct{ name, model, price, perTrial, total string }{
		// 0.5 + (1000000*4 + 128000*10)/1000000 = 5.78; 21*5.78 = 121.38.
		{"sonnet_5_6", "claude-sonnet-5-6", `{"cache_read":"0.1","cache_write_1h":"4","cache_write_5m":"2.5","context_tokens":1000000,"input":"2","model":"claude-sonnet-5-6","output":"10","output_tokens":128000}`, "5.78", "121.38"},
		// 0.5 + (1000000*8 + 128000*20)/1000000 = 11.06; 21*11.06 = 232.26.
		{"opus_5_6", "claude-opus-5-6", `{"cache_read":"0.2","cache_write_1h":"8","cache_write_5m":"5","context_tokens":1000000,"input":"4","model":"claude-opus-5-6","output":"20","output_tokens":128000}`, "11.06", "232.26"},
	} {
		t.Run(row.name, func(t *testing.T) {
			raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			file, failure := subject.Parse(raw)
			if failure != nil {
				t.Fatal(failure)
			}
			target, targetOK := file["steering"].(strictjson.Object)
			if !targetOK {
				t.Fatalf("expected object, got %T", file["steering"])
			}
			target["model"] = row.model
			p, err := plan.Build(plan.Input{Mode: plan.LiveMode, Subject: file, Scopes: []rulebook.Scope{rulebook.SteeringScope}})
			if err != nil {
				t.Fatal(err)
			}
			stated, err := p.StatedPlan(plan.StatedInput{Request: "grade", Steering: plan.SteeringPlanInput{Agent: "scripted"}})
			if err != nil {
				t.Fatal(err)
			}
			block, blockOK := stated["steering"].(strictjson.Object)
			if !blockOK {
				t.Fatalf("expected strictjson.Object, got %T", stated["steering"])
			}
			if string(strictjson.Write(block["price"])) != row.price+"\n" || block["per_trial_worst_case"] != row.perTrial || block["worst_case"] != row.total || block["expected"] != "1.6" {
				t.Fatalf("planned costs: %s", strictjson.Write(block))
			}
		})
	}
}

// LS1: accepted subject versions preserve exactly the same steering declaration.
func TestSteeringSubjectVersionPairing(t *testing.T) {
	raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, version := range []string{"1.0", "1.1", "1.2", "1.3", "1.4"} {
		t.Run(strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			file, failure := subject.Parse(raw)
			if failure != nil {
				t.Fatal(failure)
			}
			before := string(strictjson.Write(file["steering"]))
			file["subject_file_version"] = version
			parsed, failure := subject.Parse(strictjson.Write(file))
			if version == "1.0" || version == "1.1" {
				if failure == nil || failure.Rule != "QS1" {
					t.Fatalf("older version: %v", failure)
				}
				return
			}
			if failure != nil {
				t.Fatal(failure)
			}
			if string(strictjson.Write(parsed["steering"])) != before {
				t.Fatal("steering declaration changed")
			}
		})
	}
}

// LS0, LS11: historical stored forms count under the current collector revision.
func TestSteeringHistoricalPools(t *testing.T) {
	for _, version := range []string{"1.0", "1.1"} {
		t.Run(strings.ReplaceAll(version, ".", "_"), func(t *testing.T) {
			fixture := "../../testdata/formats/steering-pool/" + version
			raw, err := os.ReadFile(filepath.Join(fixture, "case.json"))
			if err != nil {
				t.Fatal(err)
			}
			var historical struct {
				Steps []struct {
					Expect struct{ Store map[string]json.RawMessage }
				}
			}
			if err := json.Unmarshal(raw, &historical); err != nil {
				t.Fatal(err)
			}
			if len(historical.Steps) == 0 || len(historical.Steps[0].Expect.Store) == 0 {
				t.Fatal("empty historical store")
			}
			root := filepath.Join(t.TempDir(), "trials")
			// Restore the historical kit's stored bytes without using today's writer.
			for name, data := range historical.Steps[0].Expect.Store {
				if strings.HasSuffix(name, ".jsonl") {
					var lines []json.RawMessage
					if err := json.Unmarshal(data, &lines); err != nil {
						t.Fatal(err)
					}
					data = nil
					for _, line := range lines {
						data = append(append(data, line...), '\n')
					}
				}
				path := filepath.Join(root, filepath.FromSlash(name))
				if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
					t.Fatal(err)
				}
				if err := os.WriteFile(path, data, 0600); err != nil {
					t.Fatal(err)
				}
			}
			raw, err = os.ReadFile(filepath.Join(fixture, "subject.json"))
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
			for _, model := range []string{"claude-sonnet-5-5", "claude-sonnet-5-6", "claude-opus-5-6"} {
				t.Run(strings.ReplaceAll(model, "-", "_"), func(t *testing.T) {
					target, targetOK := file["steering"].(strictjson.Object)
					if !targetOK {
						t.Fatalf("expected object, got %T", file["steering"])
					}
					target["model"] = model
					snapshot, err := grade.ReadSteeringSnapshot(trials, "/synthetic/subject.json", file, nil, []string{"steering"})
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
					want := 16
					if model == "claude-sonnet-5-5" {
						want = 0
					}
					if got := steering.Count(current, 16, "scripted"); got.Remaining != want {
						t.Fatalf("remaining: %+v want %d", got, want)
					}
					part, err := steering.BuildJudgePart(snapshot.Prompts, snapshot.Pools, "scripted")
					if err != nil {
						t.Fatal(err)
					}
					if len(part.Trials) != 16 {
						t.Fatalf("historical trials lost: %d", len(part.Trials))
					}
				})
			}
		})
	}
}
