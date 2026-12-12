//go:build steering_probe

package steeringprobe

import (
	"encoding/json"
	"fmt"
	"strings"
)

// ReadOnlyForwarded freezes the declared read-only set before starting a subject.
// A configured subset is checked for unsafe or undeclared names; it cannot widen policy.
func ReadOnlyForwarded(data []byte, configured []string) (map[string]int, error) {
	var file struct {
		Live struct {
			MCP struct {
				Tools []struct {
					Name   string `json:"name"`
					Effect string `json:"remote_effect"`
				} `json:"tools"`
			} `json:"mcp"`
		} `json:"live"`
	}
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, err
	}
	allowed := map[string]int{}
	writer := map[string]bool{}
	for _, tool := range file.Live.MCP.Tools {
		if tool.Effect == "none" {
			allowed[tool.Name] = 1
		} else {
			writer[tool.Name] = true
		}
	}
	for name := range writer {
		delete(allowed, name)
	}
	subset := map[string]int{}
	for _, name := range configured {
		if _, ok := allowed[name]; !ok {
			return nil, fmt.Errorf("configured tool is not declared read-only: %s", name)
		}
		subset[name] = 1
	}
	if len(configured) != 0 {
		return subset, nil
	}
	return allowed, nil
}

// ReportedCost returns only the terminal event's reported dollar amount.
func ReportedCost(t Trial) string {
	for i := len(t.Events) - 1; i >= 0; i-- {
		if t.Events[i].Type == "result" {
			return t.Events[i].TotalCostUSD.String()
		}
	}
	return ""
}

func observation(name string, held bool, evidence string) Check {
	status := checkFailed
	if held {
		status = checkPassed
	}
	if evidence == "" {
		status = checkUnknown
	}
	return Check{Name: name, Status: status, Evidence: evidence}
}

// parallelEvidence groups assistant calls by message, retaining stream order.
func parallelEvidence(events []Event) string {
	type call struct {
		id, name string
	}
	type message struct {
		calls []call
		last  int
	}
	messages := []*message{}
	byID := map[string]*message{}
	results := map[string]int{}
	position := 0
	for _, event := range events {
		var group *message
		if event.Type == "assistant" {
			var identity struct {
				ID string `json:"id"`
			}
			// The stream retains message identity in the original event.
			if json.Unmarshal(event.Raw["message"], &identity) != nil {
				identity.ID = ""
			}
			if identity.ID != "" {
				group = byID[identity.ID]
			}
			if group == nil {
				group = &message{}
				messages = append(messages, group)
				if identity.ID != "" {
					byID[identity.ID] = group
				}
			}
		}
		for _, block := range event.Message.Content {
			position++
			if group != nil && block.Type == "tool_use" {
				group.calls = append(group.calls, call{block.ID, block.Name})
				group.last = position
			}
			if event.Type == "user" && block.Type == "tool_result" {
				if _, seen := results[block.ToolUseID]; !seen {
					results[block.ToolUseID] = position
				}
			}
		}
	}
	evidence := []string{}
	for _, group := range messages {
		if len(group.calls) < 2 {
			continue
		}
		order := []string{}
		interleaved := false
		for _, call := range group.calls {
			order = append(order, call.id+":"+call.name)
			if at, ok := results[call.id]; ok && at < group.last {
				interleaved = true
			}
		}
		evidence = append(evidence, fmt.Sprintf("%s; interleaved=%t", strings.Join(order, ", "), interleaved))
	}
	return strings.Join(evidence, "; ")
}

// Observe leaves claims without direct stream evidence unknown.
func Observe(t Trial, configuredModel string) []Check {
	checks := []Check{}
	skipped := 0
	models := []string{}
	var terminal *Event
	systemPrompt := ""
	for i := range t.Events {
		event := &t.Events[i]
		if event.Type == "assistant" && event.Message.Model != "" {
			if event.Message.Model == "<synthetic>" {
				skipped++
			} else {
				models = append(models, event.Message.Model)
			}
		}
		if event.Type == "result" {
			terminal = event
		}
		if value, ok := event.Raw["system_prompt"]; ok {
			systemPrompt = string(value)
		}
	}
	evidence := ""
	checks = append(checks, sessionCheck(t))
	evidence = ""
	held := true
	for _, model := range models {
		held = held && model == configuredModel
	}
	if len(models) > 0 {
		evidence = fmt.Sprintf("configured=%s served=%q; skipped <synthetic>=%d", configuredModel, models, skipped)
	}
	modelCheck := observation("served_model", held, evidence)
	if len(models) == 0 && skipped > 0 {
		modelCheck.Status = checkUnknown
		modelCheck.Evidence = fmt.Sprintf("no served model observed; skipped <synthetic>=%d", skipped)
	}
	checks = append(checks, modelCheck)
	evidence = parallelEvidence(t.Events)
	checks = append(checks, observation("parallel_emission_order", true, evidence))
	for _, ending := range []struct{ name, subtype string }{{"turn_limit", "error_max_turns"}, {"dollar_limit", "error_max_budget_usd"}} {
		evidence = ""
		if terminal != nil && terminal.Subtype == ending.subtype {
			evidence = fmt.Sprintf("ending=%s turns=%d cost_usd=%s", terminal.Subtype, terminal.NumTurns, terminal.TotalCostUSD)
		}
		checks = append(checks, observation(ending.name, true, evidence))
	}
	checks = append(checks, observation("system_prompt", systemPrompt != "null", systemPrompt))
	cost := ReportedCost(t)
	checks = append(checks, observation("reported_cost", decimal.MatchString(cost), cost))
	return checks
}

// CanaryCheck searches model output only, excluding prompts and session metadata.
func CanaryCheck(name, marker string, t Trial) Check {
	texts := []string{}
	for _, event := range t.Events {
		if event.Type == "assistant" {
			var message struct {
				Content []struct {
					Type string `json:"type"`
					Text string `json:"text"`
				} `json:"content"`
			}
			if json.Unmarshal(event.Raw["message"], &message) == nil {
				for _, block := range message.Content {
					if block.Type == "text" && block.Text != "" {
						texts = append(texts, block.Text)
					}
				}
			}
		}

		if event.Type == "result" {
			var result string
			if json.Unmarshal(event.Raw["result"], &result) == nil && result != "" {
				texts = append(texts, result)
			}
		}
	}
	if marker == "" || len(texts) == 0 {
		return observation(name, false, "")
	}
	found := strings.Contains(strings.Join(texts, "\n"), marker)
	return observation(name, !found, fmt.Sprintf("model output observed; marker present=%t", found))
}
