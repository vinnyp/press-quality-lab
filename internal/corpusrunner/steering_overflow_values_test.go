//go:build scripted

package corpusrunner

import "maps"

func steeringCallOverflow(c map[string]any) bool {
	configs := []any{object(c["fixture"])["form_config"]}
	for _, step := range list(c["steps"]) {
		for _, edit := range list(object(step)["edits"]) {
			configs = append(configs, object(edit)["form_config"])
		}
	}
	for _, config := range configs {
		for _, edit := range list(object(object(config)["driver"])["edits"]) {
			if edit == "tool_uses" {
				return true
			}
		}
	}
	return false
}

// LS30 stops the agent while calls remain in flight. Only the permitted
// timing-dependent comparisons are removed; every other member stays visible.
func steeringOverflowOutput(doc map[string]any) map[string]any {
	out := maps.Clone(doc)
	delete(out, "call_log")
	delete(out, "store")
	strip := func(prompt map[string]any) map[string]any {
		p := maps.Clone(prompt)
		pool := maps.Clone(object(p["pool"]))
		delete(pool, "cap_refused")
		p["pool"] = pool
		return p
	}
	if record := object(out["record_steering"]); record != nil {
		record = maps.Clone(record)
		prompts := []any{}
		for _, prompt := range list(record["prompts"]) {
			prompts = append(prompts, strip(object(prompt)))
		}
		record["prompts"] = prompts
		out["record_steering"] = record
	}
	if lines, ok := out["scorecard"].([]any); ok {
		lines = append([]any{}, lines...)
		for i, line := range lines {
			if text, ok := line.(string); ok {
				if prompt := steeringJSON([]byte(text)); object(prompt["pool"])["cap_refused"] != nil {
					raw, err := steeringCanonical(strip(prompt))
					if err == nil {
						lines[i] = string(raw)
					}
				}
			}
		}
		out["scorecard"] = lines
	}
	return out
}
