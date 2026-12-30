package record

import (
	"sort"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// rowDescription names the description governing this check, before collection.
func rowDescription(ch plan.Check, mode plan.Mode, rows Object) string {
	if !mode.IsLive() {
		return "offline"
	}
	if ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" && rows["store"] != nil {
		return "store"
	}
	return "live"
}

func listedRows(p plan.Plan, mode plan.Mode, sub Object, results map[string]Resolution) Object {
	read := 0
	unproven, none, empty, locations, unused := Array{}, Array{}, Array{}, Array{}, Array{}
	declarations := append(Array{}, array(sub["commands"])...)
	if mode.IsLive() {
		declarations = append(declarations, array(object(object(sub["live"])["mcp"])["tools"])...)
	}
	for _, v := range declarations {
		declaration := object(v)
		entry := Object{"words": declaration["words"]}
		if name, ok := declaration["name"].(string); ok {
			entry = Object{"tool": name}
		}
		rows := object(declaration["rows"])
		matches := []plan.Check{}
		for _, ch := range p.Checks {
			if ch.Remote.LeftOut || !listedRowCheck(ch, mode) {
				continue
			}
			invocation := Object{"words": ch.Preimage["words"]}
			if mode.IsLive() {
				invocation = object(ch.Preimage["invocation"])
			}
			matched := false
			if tool, ok := entry["tool"].(string); ok {
				matched = invocation["tool"] == tool
			} else if words, ok := invocation["words"].(Array); ok {
				matched = strictjson.EqualJSON(plan.DeclaredCommand(sub, words)["words"], entry["words"])
			}
			if matched {
				matches = append(matches, ch)
			}
		}
		usedStore := false
		for _, ch := range matches {
			usedStore = usedStore || rowDescription(ch, mode, rows) == "store"
		}
		if mode.IsLive() && rows["store"] != nil && !usedStore {
			unused = append(unused, Object{"entry": entry, "reason": unusedStoreReason(p, sub, declaration)})
		}
		if len(matches) == 0 {
			continue
		}
		read++
		if declaration["rows"] == "none" {
			none = append(none, entry)
			continue
		}
		sort.Slice(matches, func(i, j int) bool { return matches[i].ID < matches[j].ID })
		missing := false
		for _, ch := range matches {
			missing = missing || rows[rowDescription(ch, mode, rows)] == nil
		}
		if missing {
			unproven = append(unproven, entry)
		}
		for _, name := range []string{"offline", "live", "store"} {
			selected := []plan.Check{}
			for _, ch := range matches {
				if rowDescription(ch, mode, rows) == name {
					selected = append(selected, ch)
				}
			}
			location := object(rows[name])
			if len(selected) == 0 || location == nil {
				continue
			}
			reason, inherited := location["may_be_empty"], false
			if reason == nil {
				reason = rows["may_be_empty"]
				inherited = true
			}
			if reason != nil {
				empty = append(empty, Object{"entry": entry, "description": name, "reason": reason, "inherited": inherited})
			}
			counts := Array{}
			for _, ch := range selected {
				if counted := results[ch.ID].Result.Rows; counted != nil {
					for _, run := range counted.Runs {
						var n any = strictjson.Number(strconv.FormatInt(run.Count, 10))
						if run.Status != "" {
							n = string(run.Status)
						}
						counts = append(counts, Object{"check_id": ch.ID, "run": listedNumber(run.Run), "rows": n})
					}
				}
			}
			locations = append(locations, Object{"entry": entry, "description": name, "location": location, "counts": counts})
		}
	}
	return Object{"read": listedNumber(read), "unproven": unproven, "none": none, "may_be_empty": empty, "locations": locations, "unused": unused}
}

func unusedStoreReason(p plan.Plan, sub, command Object) string {
	live := object(sub["live"])
	sync := object(live["sync"])
	var declared Object
	for _, v := range array(live["commands"]) {
		c := object(v)
		if strictjson.EqualJSON(c["words"], command["words"]) {
			declared = c
			break
		}
	}
	// Only a placeholder that prevents placement takes precedence over exclusion.
	for _, omitted := range p.Omitted {
		if omitted.Family == "source_label" && omitted.Probe == "store" && omitted.Cause == "placeholder_unfilled" && (omitted.Target == nil || strictjson.EqualJSON(omitted.Target["words"], command["words"])) {
			return "placeholder"
		}
	}
	for _, member := range []string{"remote_effect", "prints_source", "network_down"} {
		if object(declared[member])["placeholder"] != nil {
			return "placeholder"
		}
	}
	syncCommand := plan.DeclaredCommand(sub, array(sync["command"]))
	for _, v := range array(live["commands"]) {
		c := object(v)
		if c["must_not_run"] != nil && (strictjson.EqualJSON(c["words"], command["words"]) || sync["command"] != nil && strictjson.EqualJSON(c["words"], syncCommand["words"])) {
			return "excluded"
		}
	}
	if !listedScope(p, "conformance") || command["class"] == "destructive" && !listedScope(p, "destructive") {
		return "out_of_scope"
	}
	if live["sync"] == "none" {
		return "no_sync"
	}
	return "no_store_label"
}
