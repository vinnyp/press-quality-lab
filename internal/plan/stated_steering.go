package plan

import (
	"math/big"
	"sort"

	"github.com/vinnyp/press-quality-lab/internal/steering"
)

// SteeringPlanInput is the recovered steering snapshot. A nil Frozen means
// every pool is new; Conditions and Pools describe the frozen list otherwise.
type SteeringPlanInput struct {
	ClaudeCode    Object
	Agent         string
	Script        []byte
	Cap           any
	Frozen        any
	Forwarded     []string
	Conditions    map[string]string
	Pools         map[string][]steering.Trial
	ReportedCosts []string
}

// SteeringPrice returns the LS41 price row, or model_unpriced for an absent model.
func SteeringPrice(model string) (Object, error) {
	prices := map[string][]string{
		"claude-sonnet-5-6": {"2", "2.5", "4", "0.1", "10"},
		"claude-opus-5-6":   {"4", "5", "8", "0.2", "20"},
		"claude-sonnet-5-5": {"2", "2.5", "4", "0.1", "10"},
		"claude-opus-5-5":   {"4", "5", "8", "0.2", "20"},
		"claude-haiku-5-5":  {"0.5", "0.625", "1", "0.05", "2.5"},
	}
	row, ok := prices[model]
	if !ok {
		return nil, &Fault{"LS37", "model_unpriced"}
	}
	return Object{"model": model, "input": row[0], "cache_write_5m": row[1], "cache_write_1h": row[2], "cache_read": row[3], "output": row[4], "output_tokens": number(128000), "context_tokens": number(1000000)}, nil
}

func (p Plan) statedSteering(in SteeringPlanInput) (Object, error) {
	s := obj(p.input.Subject["steering"])
	price, err := SteeringPrice(text(s["model"]))
	if err != nil {
		return nil, err
	}
	prompts, writers, forwarded := Array{}, Array{}, Array{}
	remaining, replacement := 0, 0
	tier := steeringTier(in.Agent)
	for _, value := range arr(s["prompts"]) {
		prompt := obj(value)
		name := text(prompt["name"])
		declared := 40
		if prompt["declared_count"] != nil {
			declared = intValue(prompt["declared_count"])
		}
		id, e := steering.PromptID(name)
		if e != nil {
			return nil, e
		}
		var condition any
		var trials []steering.Trial
		if in.Frozen != nil {
			condition = in.Conditions[name]
			trials = in.Pools[name]
		}
		counts := steering.Count(trials, declared, tier)
		remaining += counts.Remaining
		replacement += counts.ReplacementMax
		prompts = append(prompts, Object{"name": name, "check_id": id, "condition": condition, "declared_count": number(declared), "scored": number(counts.Scored), "errored": number(counts.Errored), "scored_remaining": number(counts.Remaining), "replacement_max": number(counts.ReplacementMax)})
	}
	launches := remaining + replacement
	toolCalls, highest := 0, 0
	names := append([]string{}, in.Forwarded...)
	sort.Strings(names)
	if in.Frozen == nil {
		names = nil
	}
	for _, name := range names {
		forwarded = append(forwarded, name)
		tool := liveTool(p.input.Subject, name)
		cap := 8
		if tool["remote_effect"] == "writes" {
			cap = 2
			destructive := false
			for _, v := range arr(s["live_safe"]) {
				if obj(v)["tool"] == name {
					destructive = obj(v)["destructive"] == true
				}
			}
			writers = append(writers, Object{"tool": name, "destructive": destructive, "max_runs": number(launches * cap)})
		}
		maximum := intValue(obj(tool["calls"])["max"])
		highest = max(highest, maximum)
		toolCalls += launches * cap * maximum
	}
	calls := min(toolCalls, launches*24*highest) + (launches+1)*intValue(obj(obj(obj(p.input.Subject["live"])["mcp"])["calls_per_start"])["max"])
	expected := decimal(text(s["estimate"]))
	if len(in.ReportedCosts) > 0 {
		expected = new(big.Rat)
		for _, cost := range in.ReportedCosts {
			expected.Add(expected, decimal(cost))
		}
		expected.Quo(expected, new(big.Rat).SetInt64(int64(len(in.ReportedCosts))))
		scaled := new(big.Rat).Mul(expected, big.NewRat(1000000, 1))
		quotient, rem := new(big.Int), new(big.Int)
		quotient.QuoRem(scaled.Num(), scaled.Denom(), rem)
		if rem.Sign() > 0 {
			quotient.Add(quotient, big.NewInt(1))
		}
		expected.SetFrac(quotient, big.NewInt(1000000))
	}
	expected.Mul(expected, new(big.Rat).SetInt64(int64(remaining)))
	turn := new(big.Rat).Add(decimal(text(price["cache_write_1h"])), new(big.Rat).Mul(decimal(text(price["output"])), big.NewRat(128000, 1000000)))
	perTrial := new(big.Rat).Add(decimal("0.5"), turn)
	var script, claudeCode, credential any
	if in.Agent == "claude-code" {
		claudeCode = in.ClaudeCode
		credential = s["credential"]
	}
	if in.Agent == "scripted" {
		script = hash(in.Script)
	}
	return Object{"steering_version": "1.0", "agent": in.Agent, "agent_script": script, "claude_code": claudeCode, "credential": credential, "model": s["model"], "frozen": in.Frozen, "forwarded": forwarded, "prompts": prompts, "writers": writers, "trials": Object{"scored_remaining": number(remaining), "replacement_max": number(replacement), "launches_max": number(launches)}, "subject_calls_max": number(calls), "expected": decimalText(expected), "worst_case": decimalText(new(big.Rat).Mul(perTrial, new(big.Rat).SetInt64(int64(launches)))), "per_trial_worst_case": decimalText(perTrial), "cap": in.Cap, "price": price}, nil
}

// prompts places LS7 checks after conformance checks once the caller supplies
// conditions from a frozen list. No judge input is sent until a list exists.
func (b *liveBuilder) prompts() {
	if !b.in.includes("steering") || b.in.SteeringConditions == nil {
		return
	}
	prompts := []steering.Prompt{}
	for _, value := range arr(obj(b.in.Subject["steering"])["prompts"]) {
		prompt := obj(value)
		count := 40
		if prompt["declared_count"] != nil {
			count = intValue(prompt["declared_count"])
		}
		name := text(prompt["name"])
		prompts = append(prompts, steering.Prompt{Name: name, Condition: b.in.SteeringConditions[name], Count: count})
	}
	part, err := steering.BuildJudgePart(prompts, nil, steeringTier(b.in.SteeringAgent))
	if err != nil {
		b.err = err
		return
	}
	for _, value := range part.Required {
		required := obj(value)
		name := text(required["record"])
		if _, ok := b.in.SteeringConditions[name]; !ok {
			required["condition"] = nil
		}
		b.p.Checks = append(b.p.Checks, Check{Mode: b.in.Mode, Scopes: b.in.Scopes, Subject: b.in.Subject,
			ID: text(required["id"]), Required: required,
			Preimage: Object{"scheme": "pql-steering-prompt-1", "prompt": name}})
	}
}

func steeringTier(agent string) string {
	if agent == "scripted" {
		return "scripted"
	}
	return "live"
}
