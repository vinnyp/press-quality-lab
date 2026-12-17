package steering

import (
	"fmt"
	"slices"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Prompt identifies a required prompt and its current condition. Count is the
// effective declared count, including the subject file's default when absent.
type Prompt struct {
	Name, Condition string
	Count           int
}

// Observation is the in-memory portion of a committed observation needed for
// judge input and reporting. No transcript or uncommitted launch belongs here.
type Observation struct {
	Trial
	Index, Launch                       int
	PlanModel                           string
	Models                              []string
	Sampling                            any
	Framing, SubjectDigest, CostCharged string
	Version                             *string
	CapRefused                          int
	Recovered                           bool
}

// Pool holds committed observations for one check and condition.
type Pool struct {
	PoolKey
	Sequence      int
	DeclaredCount int
	Observations  []Observation
}

// PromptID implements the name-only preimage of LS8.
func PromptID(name string) (string, error) {
	return jcs.Digest(strictjson.Object{"scheme": "pql-steering-prompt-1", "prompt": name})
}

func number(n int) strictjson.Number { return strictjson.Number(strconv.Itoa(n)) }

func (p Prompt) check() (string, strictjson.Object, error) {
	id, err := PromptID(p.Name)
	return id, strictjson.Object{"id": id, "kind": "prompt", "dimension": "steering", "record": p.Name, "crediting": true, "empty_satisfiable": false, "asserts_emptiness": false, "precondition": nil, "declared_count": number(p.Count), "condition": p.Condition, "condition_a": nil}, err
}

func (o Observation) judgeTrial(p Pool) strictjson.Object {
	return strictjson.Object{"check_id": p.CheckID, "arm": nil, "condition": p.Condition, "trial_index": number(o.Index), "declared_count": number(p.DeclaredCount), "outcome": o.Outcome, "errored": o.ErroredRow != "", "tier": o.Tier, "model": ServedModel(o.PlanModel, o.Models), "sampling": o.Sampling, "framing": o.Framing, "evaluator": strictjson.Object{"kind": "deterministic", "model": nil}, "grade": nil}
}

// JudgePart is appended to the conformance input. Kept contains only pools of
// required prompts; absent prompts are never sent to the judge.
type JudgePart struct {
	Required, Trials strictjson.Array
	ClaimedTier      string
	Kept             map[PoolKey]bool
	Bytes            int
}

// BuildJudgePart measures each canonical check and trial separately and drops
// whole earlier pools, in global sequence order, to meet LS10's 2 MiB bound.
func BuildJudgePart(prompts []Prompt, pools []Pool, tier string) (JudgePart, error) {
	result, err := BuildBoundedPart(prompts, pools, tier)
	if err == nil && result.Bytes > 2<<20 {
		err = fmt.Errorf("LS10: current steering pools exceed size bound")
	}
	return result, err
}

// BuildBoundedPart computes the retained pools for both judge input and reports.
// Current pools remain present even when they alone exceed the input bound.
// Canonical encoding failures are returned in every run.
func BuildBoundedPart(prompts []Prompt, pools []Pool, tier string) (JudgePart, error) {
	result := JudgePart{Required: strictjson.Array{}, Trials: strictjson.Array{}, ClaimedTier: tier, Kept: map[PoolKey]bool{}}
	current := map[string]string{}
	for _, prompt := range prompts {
		id, check, err := prompt.check()
		if err != nil {
			return result, err
		}
		raw, err := jcs.Canonical(check)
		if err != nil {
			return result, err
		}
		result.Required = append(result.Required, check)
		result.Bytes += len(raw)
		current[id] = prompt.Condition
	}
	ordered := append([]Pool(nil), pools...)
	slices.SortFunc(ordered, func(a, b Pool) int { return a.Sequence - b.Sequence })
	sizes := map[PoolKey]int{}
	rows := map[PoolKey]strictjson.Array{}
	for _, pool := range ordered {
		if _, ok := current[pool.CheckID]; !ok {
			continue
		}
		result.Kept[pool.PoolKey] = true
		observations := append([]Observation(nil), pool.Observations...)
		slices.SortFunc(observations, func(a, b Observation) int { return a.Index - b.Index })
		for _, observation := range observations {
			trial := observation.judgeTrial(pool)
			raw, err := jcs.Canonical(trial)
			if err != nil {
				return result, err
			}
			sizes[pool.PoolKey] += len(raw)
			rows[pool.PoolKey] = append(rows[pool.PoolKey], trial)
		}
		result.Bytes += sizes[pool.PoolKey]
	}
	for _, pool := range ordered {
		if result.Bytes <= 2<<20 {
			break
		}
		if !result.Kept[pool.PoolKey] || current[pool.CheckID] == pool.Condition {
			continue
		}
		result.Kept[pool.PoolKey] = false
		result.Bytes -= sizes[pool.PoolKey]
	}
	for _, pool := range ordered {
		if result.Kept[pool.PoolKey] {
			result.Trials = append(result.Trials, rows[pool.PoolKey]...)
		}
	}
	return result, nil
}
