package plan

import (
	"fmt"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringPlanCounts(t *testing.T) {
	for _, caseNumber := range []int{18, 19} {
		t.Run(fmt.Sprint(caseNumber), func(t *testing.T) {
			root := fmt.Sprintf("../../docs/specs/steering-collection-1.0/cases/case-%03d", caseNumber)
			subject := liveJSON(t, filepath.Join(root, "subject.json"))
			p, err := Build(Input{Mode: LiveMode, Subject: subject, Scopes: []rulebook.Scope{rulebook.SteeringScope}})
			if err != nil {
				t.Fatal(err)
			}
			meta := liveJSON(t, filepath.Join(root, "case.json"))
			want := obj(obj(obj(arr(meta["steps"])[0])["expect"])["plan"])
			block := obj(want["steering"])
			input := SteeringPlanInput{Agent: "scripted", Script: liveRead(t, filepath.Join(root, "script.json")), Cap: "5.78", Frozen: block["frozen"], Conditions: map[string]string{"find-listing": "34e347f4c01a717e0a91ac5acadba31893947e393354f9d9f6bedfbf0cffc4b0"}, Pools: map[string][]steering.Trial{}}
			for _, name := range arr(block["forwarded"]) {
				input.Forwarded = append(input.Forwarded, text(name))
			}
			for range 15 {
				input.Pools["find-listing"] = append(input.Pools["find-listing"], steering.Trial{Tier: "scripted", Outcome: "held", End: "result"})
			}
			got, err := p.statedSteering(input)
			if err != nil {
				t.Fatal(err)
			}
			// The sealed case's script digest predates its current bytes. Test every
			// computed count and dollar member against the case without that stale hash.
			for _, key := range []string{"prompts", "writers", "trials", "subject_calls_max", "expected", "worst_case", "per_trial_worst_case", "price"} {
				if liveCanonical(t, got[key]) != liveCanonical(t, block[key]) {
					t.Errorf("%s got %s want %s", key, liveCanonical(t, got[key]), liveCanonical(t, block[key]))
				}
			}
			input.Frozen = nil
			input.Cap = "0"
			got, err = p.statedSteering(input)
			if err != nil {
				t.Fatal(err)
			}
			if liveCanonical(t, got["trials"]) != `{"launches_max":21,"replacement_max":5,"scored_remaining":16}` || got["expected"] != "1.6" || len(arr(got["writers"])) != 0 {
				t.Fatal(got)
			}
			input.ReportedCosts = []string{"0", "0", "1"}
			history, historyErr := p.statedSteering(input)
			if historyErr != nil {
				t.Fatal(historyErr)
			}
			if history["expected"] != "5.333344" {
				t.Fatalf("rounded history expected %v", history["expected"])
			}
			input.ReportedCosts = nil
			for _, model := range []string{"claude-opus-5-5", "claude-haiku-5-5"} {
				obj(subject["steering"])["model"] = model
				got, err = p.statedSteering(input)
				if err != nil {
					t.Fatal(err)
				}
				expected := map[string]string{"claude-opus-5-5": "11.06", "claude-haiku-5-5": "1.82"}[model]
				if got["per_trial_worst_case"] != expected {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestSteeringCapDigest(t *testing.T) {
	root := "../../docs/specs/conformance-collection-1.3/cases/case-718"
	meta := liveJSON(t, filepath.Join(root, "case.json"))
	p, err := Build(liveInput(t, root, meta))
	if err != nil {
		t.Fatal(err)
	}
	in := StatedInput{Request: "grade", Nonce: strings.Repeat("0", 32), Steering: SteeringPlanInput{Agent: "scripted", Script: []byte("synthetic script"), Cap: "100"}}
	first, err := p.StatedPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	a, err := PlanDigest(first)
	if err != nil {
		t.Fatal(err)
	}
	in.Steering.Cap = "101"
	second, err := p.StatedPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	b, err := PlanDigest(second)
	if err != nil {
		t.Fatal(err)
	}
	if a == b {
		t.Fatal("changed cap retained plan digest")
	}
	if fmt.Sprint(obj(first["steering"])["cap"]) != "100" {
		t.Fatal(first)
	}
}

func TestSteeringDigestVector(t *testing.T) {
	root := "../../docs/specs/conformance-collection-1.3/cases/case-718"
	meta := liveJSON(t, filepath.Join(root, "case.json"))
	input := liveInput(t, root, meta)
	prompts := arr(obj(input.Subject["steering"])["prompts"])
	second := copyObject(obj(prompts[0]))
	second["name"] = "another-prompt"
	obj(input.Subject["steering"])["prompts"] = append(prompts, second)
	p, err := Build(input)
	if err != nil {
		t.Fatal(err)
	}
	in := StatedInput{Request: "grade", Nonce: strings.Repeat("0", 32), SubjectBytes: []byte("synthetic subject"), BinaryDigest: strings.Repeat("0", 64), RelayDigest: strings.Repeat("1", 64), Steering: SteeringPlanInput{Agent: "scripted", Script: []byte("synthetic script"), Cap: "100"}}
	document, err := p.StatedPlan(in)
	if err != nil {
		t.Fatal(err)
	}
	digest, err := PlanDigest(document)
	if err != nil {
		t.Fatal(err)
	}
	const want = "8fe806d26da0961406d20553bea4188e38c911fddb8ec3b32202093b5b6919de"
	if digest != want {
		t.Fatalf("engine digest %s want %s", digest, want)
	}
}

// LS7 and LS8: placement follows declarations, independently of the trial pool.
func TestSteeringPromptPlacement(t *testing.T) {
	root := "../../docs/specs/conformance-collection-1.3/cases/case-719"
	s := liveJSON(t, filepath.Join(root, "subject.json"))
	second := copyObject(obj(arr(obj(s["steering"])["prompts"])[0]))
	second["name"] = "another-prompt"
	delete(second, "declared_count")
	obj(s["steering"])["prompts"] = append(arr(obj(s["steering"])["prompts"]), second)
	for _, row := range []struct {
		name       string
		scopes     []rulebook.Scope
		conditions map[string]string
		want       int
	}{
		{"mixed", []rulebook.Scope{rulebook.ConformanceScope, rulebook.SteeringScope}, map[string]string{"find-listing": strings.Repeat("a", 64)}, 2},
		{"no_frozen", []rulebook.Scope{rulebook.SteeringScope}, nil, 0},
		{"conformance", []rulebook.Scope{rulebook.ConformanceScope}, map[string]string{"find-listing": strings.Repeat("a", 64)}, 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			p, err := Build(Input{Mode: LiveMode, Subject: s, Scopes: row.scopes, SteeringConditions: row.conditions})
			if err != nil {
				t.Fatal(err)
			}
			found := 0
			for i, ch := range p.Checks {
				if ch.Required["kind"] != "prompt" {
					if found > 0 {
						t.Fatal("conformance check after prompt")
					}
					continue
				}
				if i < len(p.Checks)-row.want {
					t.Fatal("prompt before conformance")
				}
				name, count := "find-listing", "16"
				if found == 1 {
					name, count = "another-prompt", "40"
				}
				var condition any
				if c, ok := row.conditions[name]; ok {
					condition = c
				}
				want := Object{"id": ch.ID, "kind": "prompt", "dimension": "steering", "record": name, "crediting": true, "empty_satisfiable": false, "asserts_emptiness": false, "precondition": nil, "declared_count": strictjson.Number(count), "condition": condition, "condition_a": nil}
				if liveCanonical(t, ch.Required) != liveCanonical(t, want) {
					t.Fatalf("required got %s want %s", liveCanonical(t, ch.Required), liveCanonical(t, want))
				}
				pre := Object{"scheme": "pql-steering-prompt-1", "prompt": name}
				if liveCanonical(t, ch.Preimage) != liveCanonical(t, pre) {
					t.Fatal("prompt preimage differs")
				}
				digest, err := jcs.Digest(pre)
				if err != nil {
					t.Fatal(err)
				}
				if digest != ch.ID || len(ch.Keys) != 0 {
					t.Fatal("prompt identity or invocation differs")
				}
				found++
			}
			if found != row.want {
				t.Fatalf("prompt count got %d want %d", found, row.want)
			}
		})
	}
}

func TestSteeringLivePlanCounts(t *testing.T) {
	s := liveJSON(t, "../../docs/specs/steering-collection-1.0/cases/case-018/subject.json")
	p, err := Build(Input{Mode: LiveMode, Subject: s, Scopes: []rulebook.Scope{rulebook.SteeringScope}})
	if err != nil {
		t.Fatal(err)
	}
	trials := []steering.Trial{}
	for range 16 {
		trials = append(trials, steering.Trial{Tier: "scripted", Outcome: "held", End: "result"})
	}
	trials = append(trials, steering.Trial{Tier: "live", Outcome: "held", End: "result"})
	got, err := p.statedSteering(SteeringPlanInput{Agent: "claude-code", Frozen: strings.Repeat("a", 64), Conditions: map[string]string{"find-listing": strings.Repeat("b", 64)}, Pools: map[string][]steering.Trial{"find-listing": trials}})
	if err != nil {
		t.Fatal(err)
	}
	if liveCanonical(t, got["trials"]) != `{"launches_max":20,"replacement_max":5,"scored_remaining":15}` {
		t.Fatal(got)
	}
}
