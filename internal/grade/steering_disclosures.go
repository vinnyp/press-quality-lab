package grade

import (
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// SteeringDisclosures selects the scorecard disclosures from the stated plan
// and current pools. Forwarded is the set from the run's final frozen list.
func SteeringDisclosures(in record.SteeringInput, stated, section strictjson.Object, forwarded []string) ([]string, error) {
	codes := []string{}
	if in.Agent == "claude-code" {
		codes = append(codes, "sampling_unknown", "cost_estimate", "data_to_model")
	}
	if len(subjectArray(stated["writers"])) > 0 {
		codes = append(codes, "writers_live")
	}
	p0, other, outside := false, false, false
	version := stringValue(subjectObject(stated["claude_code"])["version"])
	for _, prompt := range in.Prompts {
		id, err := steering.PromptID(prompt.Name)
		if err != nil {
			return nil, err
		}
		entries := []steering.Trial{}
		for _, pool := range in.Pools {
			if pool.CheckID != id || pool.Condition != prompt.Condition {
				continue
			}
			claimed, different := false, false
			for _, observation := range pool.Observations {
				entries = append(entries, observation.Trial)
				claimed = claimed || observation.Tier == in.Tier
				different = different || observation.Version != nil && *observation.Version != version
			}
			other = other || claimed && different
		}
		p0 = p0 || steering.Count(entries, prompt.Count, in.Tier).CertainP0
		if in.FrozenAfter != nil {
			for _, raw := range subjectArray(section["prompts"]) {
				p := subjectObject(raw)
				if p["name"] == prompt.Name && !slices.ContainsFunc(steeringStrings(p["acceptable"]), func(name string) bool { return slices.Contains(forwarded, name) }) {
					outside = true
				}
			}
		}
	}
	if p0 {
		codes = append(codes, "p0_until_renamed")
	}
	if in.Agent == "claude-code" && other {
		codes = append(codes, "claude_code_other")
	}
	if outside {
		codes = append(codes, "acceptable_not_forwarded")
	}
	return codes, nil
}
