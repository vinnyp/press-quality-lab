package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"reflect"
)

// A multi-command planted probe has no top-level budget (QE2). Its parameters
// retain the budget of each invocation, as QS6 requires.
func invocationBudget(ch plan.Check, key plan.Object) any {
	if ch.Mode.IsLive() {
		if key["kind"] == "server_start" {
			return discoveryObject(discoveryObject(ch.Subject["live"])["mcp"])["start_budget_seconds"]
		}
		if key["kind"] == "tool_call" {
			if discoveryObject(key["start"])["runbook"] != nil {
				return ch.Preimage["budget_seconds"]
			}
			return plan.MCPTool(ch.Subject, key["tool"])["budget_seconds"]
		}
	}
	budget := ch.Preimage["budget_seconds"]
	if budget == nil && ch.Mode.IsLive() {
		words, ok := key["words"].(plan.Array)
		if !ok {
			return nil
		}
		return plan.DeclaredCommand(ch.Subject, words)["budget_seconds"]
	}
	if budget != nil || ch.Preimage["probe"] != "planted_secret" {
		return budget
	}
	parameters, ok := ch.Preimage["parameters"].(plan.Object)
	if !ok {
		return nil
	}
	commands, ok := parameters["commands"].(plan.Array)
	if !ok {
		return nil
	}
	for _, value := range commands {
		command, ok := value.(plan.Object)
		if ok && reflect.DeepEqual(command["words"], key["words"]) {
			return command["budget_seconds"]
		}
	}
	return nil
}
