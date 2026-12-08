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
		if placeholder(live[field]) && !(ch.Mode == plan.ReplayMode && field == "cost_unit") {
			return true
		}
	}
	for _, v := range array(live["credentials"]) {
		c := object(v)
		if placeholder(c["form"]) || placeholder(c["env"]) && (ch.Mode != plan.ReplayMode || replayNeedsPlaceholderCredential(ch)) {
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
					return checkEntryDependency(ch, c)
				}
			}
			return true
		}
	}
	if family != "mcp" && inv["tool"] != nil {
		for _, v := range array(object(live["mcp"])["tools"]) {
			c := object(v)
			if strictjson.EqualJSON(c["name"], inv["tool"]) {
				return checkEntryDependency(ch, c)
			}
		}
		return true
	}
	if family == "sync" && placeholder(live["sync"]) {
		return true
	}
	if family == "source_label" && (placeholder(live["source_field"]) || ch.Preimage["probe"] == "store" && placeholder(live["sync"])) {
		return true
	}
	if family == "key_leak" {
		return placeholder(live["key_file"]) || placeholder(live["store_max_bytes"])
	}
	if ch.Preimage["probe"] == "discovery" || family == "discovery" {
		return false
	}
	wordsToCheck := liveSyncWords(ch)
	if words := inv["words"]; words != nil {
		wordsToCheck = append(wordsToCheck, array(words))
	}
	for _, words := range wordsToCheck {
		command := plan.DeclaredCommand(ch.Subject, array(words))
		found := false
		for _, v := range array(live["commands"]) {
			c := object(v)
			if strictjson.EqualJSON(c["words"], command["words"]) {
				found = true
				if family == "error_path" && c["prints_source"] == true && placeholder(live["source_field"]) {
					return true
				}
				if checkEntryDependency(ch, c) {
					return true
				}
			}
		}
		if !found {
			return true
		}
	}
	return false
}

// liveSyncWords lists the subject commands each sync check would run, in run order.
func liveSyncWords(ch plan.Check) []strictjson.Array {
	if ch.Preimage["family"] != "sync" {
		return nil
	}
	s := object(object(ch.Subject["live"])["sync"])
	if s == nil || s["command"] == nil || placeholder(s) {
		return nil
	}
	words := []strictjson.Array{array(s["command"])}
	switch ch.Preimage["probe"] {
	case "list", "completeness", "enumeration":
		words = append(words, array(object(s["list"])["words"]))
	case "search", "nonsense":
		words = append(words, array(object(s["search"])["words"]))
	case "count":
		words = append(words, array(object(s["count"])["words"]))
	}
	return words
}

// LiveDependency reports live declarations that leave this invocation unrun.
// It excludes QS5 dependencies such as declared_count, which QO7 handles.
func LiveDependency(ch plan.Check) bool { return liveCheckDependency(ch) }

func replayNeedsPlaceholderCredential(ch plan.Check) bool {
	if ch.Preimage["family"] == "discovery" {
		return false
	}
	if object(ch.Preimage["invocation"]) != nil {
		return plan.LiveNeedsCredential(ch.Subject, ch.Preimage)
	}
	live := object(ch.Subject["live"])
	if ch.Preimage["family"] == "key_leak" {
		return true
	}
	for _, words := range liveSyncWords(ch) {
		command := plan.DeclaredCommand(ch.Subject, words)
		for _, v := range array(live["commands"]) {
			c := object(v)
			if strictjson.EqualJSON(c["words"], command["words"]) && c["needs_credential"] == true {
				return true
			}
		}
	}
	if ch.Preimage["family"] == "mcp" {
		for _, v := range array(object(live["mcp"])["tools"]) {
			if object(v)["needs_credential"] == true {
				return true
			}
		}
	}
	return false
}
func checkEntryDependency(ch plan.Check, c strictjson.Object) bool {
	if ch.Mode != plan.ReplayMode {
		return liveEntryDependency(c)
	}
	copy := strictjson.Object{}
	for k, v := range c {
		if k != "cost_per_call" {
			copy[k] = v
		}
	}
	return liveEntryDependency(copy)
}

// Replay credential placeholders use QE12, as QL40's settled reading requires.
func replayCredentialPlaceholder(ch plan.Check) bool {
	for _, v := range array(object(ch.Subject["live"])["credentials"]) {
		c := object(v)
		if placeholder(c["form"]) || placeholder(c["env"]) && replayNeedsPlaceholderCredential(ch) {
			return true
		}
	}
	return false
}
