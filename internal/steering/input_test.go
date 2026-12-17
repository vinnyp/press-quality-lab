package steering

import (
	"encoding/json"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func inputPool(t *testing.T, condition string, sequence, n int) Pool {
	t.Helper()
	id, err := PromptID("find-listing")
	if err != nil {
		t.Fatal(err)
	}
	pool := Pool{PoolKey: PoolKey{id, condition}, Sequence: sequence, DeclaredCount: 16}
	for i := 0; i < n; i++ {
		pool.Observations = append(pool.Observations, Observation{Trial: Trial{Outcome: "held", End: "result", Tier: "live"}, Index: i, PlanModel: "model", Framing: strings.Repeat("f", 64)})
	}
	return pool
}

func TestJudgePartFieldsAndVerdicts(t *testing.T) {
	for _, row := range []struct {
		name, outcome, want string
		n, code             int
	}{{"green", "held", "GREEN", 16, 0}, {"red", "not_held", "RED", 16, 1}, {"short", "held", "HARNESS", 15, 4}} {
		t.Run(row.name, func(t *testing.T) {
			pool := inputPool(t, strings.Repeat("c", 64), 1, row.n)
			for i := range pool.Observations {
				pool.Observations[i].Outcome = row.outcome
			}
			part, err := BuildJudgePart([]Prompt{{"find-listing", pool.Condition, 16}}, []Pool{pool}, "live")
			if err != nil {
				t.Fatal(err)
			}
			doc := strictjson.Object{"request": "grade", "scope": strictjson.Array{"steering"}, "claimed_tier": part.ClaimedTier, "required": part.Required, "trials": part.Trials, "evidence": strictjson.Array{}, "markers": strictjson.Array{}, "baseline": nil, "retired": strictjson.Array{}, "accepted_regressions": strictjson.Array{}, "subject_facts": strictjson.Object{"read_only": false, "has_destructive_ops": true, "store_backed": true, "has_cli": true, "bounding": "declared"}}
			raw, code, defect := judge.Safe(judge.Judge, strictjson.Write(doc))
			if defect != nil {
				t.Fatal(defect)
			}
			if code != row.code || !strings.Contains(string(raw), `"state":"`+row.want+`"`) {
				t.Fatalf("judge code %d: %s", code, raw)
			}
			want := `{"arm":null,"check_id":"a67de18ed86abc0dd126017868e93adc8f6145c7c7e5bc7264bafc76f3adf6f8","condition":"` + pool.Condition + `","declared_count":16,"errored":false,"evaluator":{"kind":"deterministic","model":null},"framing":"` + strings.Repeat("f", 64) + `","grade":null,"model":"model","outcome":"` + row.outcome + `","sampling":null,"tier":"live","trial_index":0}`
			got, err := jcs.Canonical(part.Trials[0])
			if err != nil {
				t.Fatal(err)
			}
			if string(got) != want {
				t.Fatalf("trial fields got %s want %s", got, want)
			}
		})
	}
}

func TestJudgePartBoundKeepsCurrent(t *testing.T) {
	current := inputPool(t, strings.Repeat("c", 64), 1, 100)
	pools := []Pool{current}
	for i := 2; i < 60; i++ {
		pools = append(pools, inputPool(t, fmt.Sprintf("%064x", i), i, 100))
	}
	// Supply reverse order: the builder must use pool sequence, not slice order.
	for i, j := 0, len(pools)-1; i < j; i, j = i+1, j-1 {
		pools[i], pools[j] = pools[j], pools[i]
	}
	part, err := BuildJudgePart([]Prompt{{"find-listing", current.Condition, 16}}, pools, "live")
	if err != nil {
		t.Fatal(err)
	}
	if !part.Kept[current.PoolKey] {
		t.Fatal("current pool was dropped")
	}
	if part.Kept[PoolKey{current.CheckID, fmt.Sprintf("%064x", 2)}] {
		t.Fatal("oldest earlier pool was kept")
	}
	size := 0
	for _, items := range []strictjson.Array{part.Required, part.Trials} {
		for _, item := range items {
			raw, err := jcs.Canonical(item)
			if err != nil {
				t.Fatal(err)
			}
			size += len(raw)
		}
	}
	if size != part.Bytes || size > 2097152 {
		t.Fatalf("canonical size %d reported %d", size, part.Bytes)
	}
	// The first retained earlier pool would cross the bound if its predecessor
	// were kept, proving the decision used the 2 MiB threshold rather than 1 MiB.
	first := 0
	for i := 2; i < 60; i++ {
		if part.Kept[PoolKey{current.CheckID, fmt.Sprintf("%064x", i)}] {
			first = i
			break
		}
	}
	prior := inputPool(t, fmt.Sprintf("%064x", first-1), first-1, 100)
	extra := 0
	for _, o := range prior.Observations {
		raw, err := jcs.Canonical(o.judgeTrial(prior))
		if err != nil {
			t.Fatal(err)
		}
		extra += len(raw)
	}
	if size+extra <= 2097152 {
		t.Fatalf("dropped too many pools: %d + %d", size, extra)
	}
}

func TestJudgePartStoredValuesAndOrder(t *testing.T) {
	earlier := inputPool(t, strings.Repeat("a", 64), 1, 2)
	earlier.Observations[0].Tier = "scripted"
	earlier.Observations[0].Sampling = strictjson.Object{"temperature": strictjson.Number("0.5")}
	earlier.Observations[0].Models = []string{"<synthetic>", "model", "changed"}
	earlier.Observations[0], earlier.Observations[1] = earlier.Observations[1], earlier.Observations[0]
	current := inputPool(t, strings.Repeat("b", 64), 2, 1)
	unrelated := current
	unrelated.CheckID = "removed"
	part, err := BuildJudgePart([]Prompt{{"find-listing", current.Condition, 16}}, []Pool{current, unrelated, earlier}, "live")
	if err != nil {
		t.Fatal(err)
	}
	if len(part.Trials) != 3 || len(part.Kept) != 2 {
		t.Fatalf("unrequired pool included: %+v", part)
	}
	first, ok := part.Trials[0].(strictjson.Object)
	if !ok {
		t.Fatal("trial is not an object")
	}
	if first["tier"] != "scripted" || first["model"] != "changed" || first["trial_index"] != strictjson.Number("0") || !reflect.DeepEqual(first["sampling"], strictjson.Object{"temperature": strictjson.Number("0.5")}) {
		t.Fatalf("stored values lost: %s", strictjson.Write(first))
	}
	raw, err := json.Marshal(part.Required)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "find-listing") {
		t.Fatal("prompt absent")
	}
}

func TestBoundedPartKeptPools(t *testing.T) {
	for _, name := range []string{"fits", "oldest_first", "current_over_bound"} {
		t.Run(name, func(t *testing.T) {
			current := inputPool(t, "current", 1, 1)
			oldest := inputPool(t, "oldest", 2, 1)
			newer := inputPool(t, "newer", 3, 1)
			if name == "oldest_first" {
				oldest.Observations[0].Framing = strings.Repeat("x", 2<<20)
			}
			if name == "current_over_bound" {
				current.Observations[0].Framing = strings.Repeat("x", 2<<20)
			}
			prompts := []Prompt{{"find-listing", current.Condition, 16}}
			pools := []Pool{newer, oldest, current}
			part, err := BuildBoundedPart(prompts, pools, "live")
			if err != nil {
				t.Fatal(err)
			}
			if !part.Kept[current.PoolKey] {
				t.Fatal("current pool was dropped")
			}
			wantOldest, wantNewer := name == "fits", name != "current_over_bound"
			if part.Kept[oldest.PoolKey] != wantOldest || part.Kept[newer.PoolKey] != wantNewer {
				t.Fatalf("earlier kept oldest=%v newer=%v want %v %v", part.Kept[oldest.PoolKey], part.Kept[newer.PoolKey], wantOldest, wantNewer)
			}
			if name == "current_over_bound" {
				if part.Bytes <= 2<<20 || len(part.Trials) != 1 {
					t.Fatal("oversized current pool lost")
				}
				_, err = BuildJudgePart(prompts, pools, "live")
				if err == nil || !strings.Contains(err.Error(), "current steering pools exceed size bound") {
					t.Fatalf("judge bound error=%v", err)
				}
			}
		})
	}
}
