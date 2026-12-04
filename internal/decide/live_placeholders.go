package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// liveDependency inspects declaration positions only, never literal payloads,
// tool arguments, source labels, or expected values that resemble placeholders.
func liveDependency(live strictjson.Object) bool {
	for _, field := range []string{"base_url", "origin", "base_path", "cost_unit", "store_max_bytes", "config_paths", "key_file", "source_field", "personal_args", "mcp", "sync"} {
		if placeholder(live[field]) {
			return true
		}
	}
	for _, v := range array(live["credentials"]) {
		c := object(v)
		if placeholder(c["env"]) || placeholder(c["form"]) {
			return true
		}
	}
	for _, v := range array(live["commands"]) {
		if liveEntryDependency(object(v)) {
			return true
		}
	}
	mcp := object(live["mcp"])
	if placeholder(mcp["output_budget"]) {
		return true
	}
	for _, v := range array(mcp["tools"]) {
		if liveEntryDependency(object(v)) {
			return true
		}
	}
	return false
}
func liveEntryDependency(c strictjson.Object) bool {
	for _, field := range []string{"remote_effect", "remote_safe", "local_writes", "calls", "cost_per_call", "needs_credential", "network_down", "prints_source"} {
		if placeholder(c[field]) {
			return true
		}
	}
	return false
}
func liveCheckDependency(ch plan.Check) bool {
	live := object(ch.Subject["live"])
	// Global declarations control safe generation and the real-home/key scans.
	for _, field := range []string{"base_url", "origin", "base_path", "cost_unit", "config_paths"} {
		if placeholder(live[field]) {
			return true
		}
	}
	for _, v := range array(live["credentials"]) {
		c := object(v)
		if placeholder(c["env"]) || placeholder(c["form"]) {
			return true
		}
	}
	family := ch.Preimage["family"]
	if family != nil && placeholder(live["personal_args"]) {
		return true
	}
	inv := object(ch.Preimage["invocation"])
	if family == "mcp" {
		if placeholder(live["mcp"]) {
			return true
		}
		m := object(live["mcp"])
		if ch.Preimage["probe"] == "forced_budget" && placeholder(m["output_budget"]) {
			return true
		}
		if name, ok := inv["tool"].(string); ok {
			for _, v := range array(m["tools"]) {
				c := object(v)
				if c["name"] == name {
					return liveEntryDependency(c)
				}
			}
			return true
		}
	}
	if family != "mcp" && inv["tool"] != nil {
		for _, v := range array(object(live["mcp"])["tools"]) {
			c := object(v)
			if strictjson.EqualJSON(c["name"], inv["tool"]) {
				return liveEntryDependency(c)
			}
		}
		return true
	}
	if family == "sync" && placeholder(live["sync"]) {
		return true
	}
	if family == "source_label" && placeholder(live["source_field"]) {
		return true
	}
	if family == "key_leak" {
		return placeholder(live["key_file"]) || placeholder(live["store_max_bytes"])
	}
	if ch.Preimage["probe"] == "discovery" || family == "discovery" {
		return false
	}
	if words := inv["words"]; words != nil {
		command := plan.DeclaredCommand(ch.Subject, array(words))
		found := false
		for _, v := range array(live["commands"]) {
			c := object(v)
			if strictjson.EqualJSON(c["words"], command["words"]) {
				found = true
				if liveEntryDependency(c) {
					return true
				}
			}
		}
		return !found
	}
	return false
}
