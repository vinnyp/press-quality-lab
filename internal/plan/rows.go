package plan

import "github.com/vinnyp/press-quality-lab/internal/subject"

// RowPolicy is the mode-specific declaration fixed before collection.
type RowPolicy struct {
	Location   subject.RowLocation
	MayBeEmpty bool
}

func placeRows(s Object, mode Mode, pre Object, credit, empty bool) (*RowPolicy, bool, bool) {
	family := pre["probe"]
	invocation := Object{"words": pre["words"]}
	modeName := "offline"
	if mode.IsLive() {
		family = pre["family"]
		invocation = obj(pre["invocation"])
		modeName = "live"
	}
	switch family {
	case "byte_bound", "exit_codes", "store_unchanged", "determinism", "source_label":
	case "mcp":
		if pre["probe"] != "call" && pre["probe"] != "bounding" {
			return nil, credit, empty
		}
	default:
		return nil, credit, empty
	}
	var declaration Object
	if name, ok := invocation["tool"].(string); ok {
		for _, v := range arr(obj(obj(s["live"])["mcp"])["tools"]) {
			entry := obj(v)
			if entry["name"] == name {
				declaration = entry
				break
			}
		}
	} else if words, ok := invocation["words"].(Array); ok {
		declaration = DeclaredCommand(s, words)
	}
	rows := obj(declaration["rows"])
	if mode.IsLive() && family == "source_label" && pre["probe"] == "store" && rows["store"] != nil {
		modeName = "store"
	}
	location := obj(rows[modeName])
	if location == nil {
		return nil, credit, empty
	}
	policy := &RowPolicy{Location: *subject.DeclarationRowLocation(location), MayBeEmpty: rows["may_be_empty"] != nil || location["may_be_empty"] != nil}
	parameters := Object{}
	for k, v := range obj(pre["parameters"]) {
		parameters[k] = v
	}
	identityLocation := Object{}
	for name, value := range location {
		if name != "may_be_empty" {
			identityLocation[name] = value
		}
	}
	parameters["rows"] = Object{"location": identityLocation, "may_be_empty": policy.MayBeEmpty}
	pre["parameters"] = parameters
	if policy.MayBeEmpty {
		credit = false
		empty = false
	}
	return policy, credit, empty
}
