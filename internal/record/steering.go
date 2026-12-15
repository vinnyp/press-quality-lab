package record

import (
	"slices"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func steeringNumber(n int) strictjson.Number { return strictjson.Number(strconv.Itoa(n)) }
func nullableString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// SteeringPoolCounts describes one claimed-tier pool. Ends and cap refusals
// cover every trial; errored rows cover only judge T3's span.
func SteeringPoolCounts(pool steering.Pool, tier string) Object {
	observations := append([]steering.Observation(nil), pool.Observations...)
	slices.SortFunc(observations, func(a, b steering.Observation) int { return a.Index - b.Index })
	entries := make([]steering.Trial, len(observations))
	for i, o := range observations {
		entries[i] = o.Trial
	}
	counts := steering.Count(entries, pool.DeclaredCount, tier)
	ends, errors := Object{}, Object{}
	errorCounts := map[string]int{}
	for kind, n := range counts.Ends {
		ends[kind] = steeringNumber(n)
	}
	builds, versions := map[string]bool{}, map[string]bool{}
	scored, capRefused := 0, 0
	for _, o := range observations {
		if o.Tier != tier {
			continue
		}
		if scored < pool.DeclaredCount {
			if o.ErroredRow != "" {
				errorCounts[o.ErroredRow]++
			} else {
				scored++
			}
		}
		capRefused += o.CapRefused
		builds[o.SubjectDigest] = true
		if o.Version != nil {
			versions[*o.Version] = true
		}
	}
	for row, n := range errorCounts {
		errors[row] = steeringNumber(n)
	}
	sortedSet := func(set map[string]bool) Array {
		names := make([]string, 0, len(set))
		for name := range set {
			names = append(names, name)
		}
		slices.Sort(names)
		result := Array{}
		for _, name := range names {
			result = append(result, name)
		}
		return result
	}
	var sequence any
	if counts.Trials > 0 {
		sequence = steeringNumber(pool.Sequence)
	}
	return Object{"sequence": sequence, "trials": steeringNumber(counts.Trials), "counted": steeringNumber(counts.Scored), "held": steeringNumber(counts.Held), "errored": errors, "ends": ends, "cap_refused": steeringNumber(capRefused), "builds": sortedSet(builds), "versions": sortedSet(versions)}
}

// SteeringTrial is a trial this run added, including recovery's trials.
type SteeringTrial struct {
	Prompt      string
	Observation steering.Observation
}

// SteeringLaunchFailure is not a trial. Launch zero denotes the tool-list check.
type SteeringLaunchFailure struct {
	Launch      int
	Prompt, Row string
}

// SteeringInput contains already observed facts; assembling it starts no run.
// Added and Failures are in run order, with recovery first.
type SteeringInput struct {
	Agent, Tier               string
	FrozenBefore, FrozenAfter *string
	Prompts                   []steering.Prompt
	Pools                     []steering.Pool
	Kept                      map[steering.PoolKey]bool
	Added                     []SteeringTrial
	Failures                  []SteeringLaunchFailure
	Spent                     string
	Cap                       *string
	Stop                      steering.Stop
	RealHomeChanged           bool
	Disclosures               []string
}

// Steering builds only the record's steering member. The caller publishes it
// only when the judge ran, as LS34 requires.
func Steering(in SteeringInput) (Object, error) {
	prompts, trials, failures, disclosures := Array{}, Array{}, Array{}, Array{}
	pools := append([]steering.Pool(nil), in.Pools...)
	slices.SortFunc(pools, func(a, b steering.Pool) int { return a.Sequence - b.Sequence })
	for _, p := range in.Prompts {
		id, err := steering.PromptID(p.Name)
		if err != nil {
			return nil, err
		}
		current := steering.Pool{DeclaredCount: p.Count}
		earlier := Array{}
		for _, pool := range pools {
			if pool.CheckID != id {
				continue
			}
			if pool.Condition == p.Condition {
				current = pool
				continue
			}
			counts := SteeringPoolCounts(pool, in.Tier)
			if counts["trials"] == steeringNumber(0) {
				continue
			}
			earlier = append(earlier, Object{"condition": pool.Condition, "sequence": steeringNumber(pool.Sequence), "counts": counts, "judged": in.Kept[pool.PoolKey]})
		}
		prompts = append(prompts, Object{"name": p.Name, "check_id": id, "condition": nullableString(p.Condition), "declared_count": steeringNumber(p.Count), "pool": SteeringPoolCounts(current, in.Tier), "earlier": earlier})
	}
	for _, added := range in.Added {
		o := added.Observation
		var version any
		if o.Version != nil {
			version = *o.Version
		}
		trials = append(trials, Object{"launch": steeringNumber(o.Launch), "prompt": added.Prompt, "index": steeringNumber(o.Index), "outcome": o.Outcome, "errored_row": nullableString(o.ErroredRow), "end": o.End, "cost_charged": o.CostCharged, "claude_code_version": version})
	}
	for _, failure := range in.Failures {
		var launch, prompt any
		if failure.Launch != 0 {
			launch = steeringNumber(failure.Launch)
			prompt = failure.Prompt
		}
		failures = append(failures, Object{"launch": launch, "prompt": prompt, "row": failure.Row})
	}
	// The record's order is json-shapes §23's; the terminal uses LS36's order.
	for _, code := range []string{"sampling_unknown", "cost_estimate", "data_to_model", "writers_live", "p0_until_renamed", "claude_code_other", "acceptable_not_forwarded"} {
		if slices.Contains(in.Disclosures, code) {
			disclosures = append(disclosures, code)
		}
	}
	var before, after, cap any
	if in.FrozenBefore != nil {
		before = *in.FrozenBefore
	}
	if in.FrozenAfter != nil {
		after = *in.FrozenAfter
	}
	if in.Cap != nil {
		cap = *in.Cap
	}
	return Object{"steering_version": "1.0", "agent": in.Agent, "frozen": Object{"before": before, "after": after}, "prompts": prompts, "trials": trials, "launch_failures": failures, "spent": in.Spent, "cap": cap, "stop": Object{"kind": in.Stop.Kind, "prompt": nullableString(in.Stop.Prompt), "tool": nullableString(in.Stop.Tool)}, "complete": in.Stop.Kind == "completed", "real_home_changed": in.RealHomeChanged, "disclosures": disclosures}, nil
}

// SteeringUnrequiredPools lists stored pools for prompts no longer in the file.
// They are scorecard facts only and never enter the judge input or record.
func SteeringUnrequiredPools(in SteeringInput) (Array, error) {
	required := map[string]bool{}
	for _, prompt := range in.Prompts {
		id, err := steering.PromptID(prompt.Name)
		if err != nil {
			return nil, err
		}
		required[id] = true
	}
	pools := slices.Clone(in.Pools)
	slices.SortFunc(pools, func(a, b steering.Pool) int { return a.Sequence - b.Sequence })
	out := Array{}
	for _, pool := range pools {
		if !required[pool.CheckID] {
			out = append(out, Object{"check_id": pool.CheckID, "condition": pool.Condition, "sequence": steeringNumber(pool.Sequence)})
		}
	}
	return out, nil
}
