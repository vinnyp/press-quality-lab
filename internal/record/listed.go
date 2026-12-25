package record

import (
	"sort"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Listed builds the display facts of QE25 outside the judge input.
func Listed(p plan.Plan, mode plan.Mode, sub Object, results map[string]Resolution, runs []observe.Invocation) Object {
	listed := Object{"probes": nil, "refusals": nil, "rows": nil, "hints": nil, "exclusions": nil}
	if mode.IsLive() {
		// Supply context even when the conformance required set is empty.
		context := p
		context.Checks = append([]plan.Check{{Mode: mode, Subject: sub}}, p.Checks...)
		listed = LiveListed(context, runs)
	} else {
		listed["probes"] = listedProbes(p, sub, results)
		if listedScope(p, "destructive") {
			listed["refusals"] = listedRefusals(p, sub, results)
		}
	}
	if listedScope(p, "conformance") || listedScope(p, "destructive") {
		listed["rows"] = listedRows(p, mode, sub, results)
	}
	return listed
}

func listedScope(p plan.Plan, name string) bool {
	for _, scope := range p.Scopes {
		if string(scope) == name {
			return true
		}
	}
	return false
}

func listedProbes(p plan.Plan, sub Object, results map[string]Resolution) Object {
	safe, unknown, long, unknownMissing, longMissing := 0, 0, 0, 0, 0
	opts := Array{}
	for _, v := range array(sub["commands"]) {
		command := object(v)
		if command["class"] == "safe" {
			safe++
		}
		for _, probe := range []string{"unknown_flag", "long_argument"} {
			if reason := object(command["probe_opt_outs"])[probe]; reason != nil {
				opts = append(opts, Object{"words": command["words"], "probe": probe, "reason": reason})
			}
		}
	}
	undecided := map[string]bool{}
	for _, ch := range p.Checks {
		resolution, decided := results[ch.ID]
		r := resolution.Result
		if probe, ok := ch.Preimage["probe"].(string); ok && !decided {
			undecided[probe] = true
		}
		switch ch.Preimage["probe"] {
		case "unknown_flag":
			unknown++
			if r.Outcome == decide.NotObserved {
				unknownMissing++
			}
		case "long_argument":
			long++
			if r.Outcome == decide.NotObserved {
				longMissing++
			}
		}
	}
	// QE25: a grade that ended before its checks were decided has no count.
	missed := func(probe string, count int) any {
		if undecided[probe] {
			return nil
		}
		return listedNumber(count)
	}
	var store any
	if v, ok := object(sub["facts"])["store_backed"].(bool); ok {
		store = v
	}
	return Object{"safe_commands": listedNumber(safe), "unknown_flag": listedNumber(unknown), "long_argument": listedNumber(long), "not_measured": Object{"unknown_flag": missed("unknown_flag", unknownMissing), "long_argument": missed("long_argument", longMissing)}, "store_backed": store, "opt_outs": opts}
}

func listedBool(v *bool) any {
	if v == nil {
		return nil
	}
	return *v
}

func listedRefusals(p plan.Plan, sub Object, results map[string]Resolution) Object {
	destructive := 0
	without, checks := Array{}, Array{}
	for _, v := range array(sub["commands"]) {
		command := object(v)
		if command["class"] != "destructive" {
			continue
		}
		destructive++
		if command["refusal"] == nil {
			without = append(without, command["words"])
		}
	}
	checksByID := append([]plan.Check(nil), p.Checks...)
	sort.Slice(checksByID, func(i, j int) bool { return checksByID[i].ID < checksByID[j].ID })
	for _, ch := range checksByID {
		if ch.Preimage["probe"] != "refusal" {
			continue
		}
		command := plan.DeclaredCommand(sub, array(ch.Preimage["words"]))
		declaration := object(command["refusal"])
		names := []string{}
		for name := range object(declaration["env"]) {
			names = append(names, name)
		}
		sort.Strings(names)
		env := Array{}
		for _, name := range names {
			env = append(env, name)
		}
		row := Object{"check_id": ch.ID, "words": ch.Preimage["words"], "args": declaration["args"], "env_names": env, "text": declaration["text"], "confirm": declaration["confirm"], "read_back": declaration["read_back"], "seed_has_content": nil, "store_bytes_changed": nil, "confirmed_killed": nil, "confirmed_removed_file": nil, "read_back_differed": nil, "changed_paths": Array{}, "remote_effect_not_seen": false}
		_, seedPlaceholder := object(sub["seed"])["placeholder"]
		if len(results) > 0 && !seedPlaceholder {
			row["seed_has_content"] = listedSeedHasContent(ch)
		}
		if detail := results[ch.ID].Result.Refusal; detail != nil {
			row["seed_has_content"] = listedBool(detail.SeedHasContent)
			row["store_bytes_changed"] = listedBool(detail.StoreBytesChanged)
			row["confirmed_killed"] = listedBool(detail.ConfirmedKilled)
			row["confirmed_removed_file"] = listedBool(detail.ConfirmedRemovedSeed)
			row["read_back_differed"] = listedBool(detail.ReadConfirmedDiffered)
			row["remote_effect_not_seen"] = detail.KillOnly
			paths := Array{}
			for _, path := range detail.ChangedPaths {
				paths = append(paths, path)
			}
			row["changed_paths"] = paths
		}
		checks = append(checks, row)
	}
	return Object{"destructive_commands": listedNumber(destructive), "without": without, "checks": checks}
}

func listedRowCheck(ch plan.Check, mode plan.Mode) bool {
	family := ch.Preimage["probe"]
	if mode.IsLive() {
		family = ch.Preimage["family"]
	}
	switch family {
	case "byte_bound", "exit_codes", "store_unchanged":
		return true
	case "determinism", "source_label":
		return mode.IsLive()
	case "mcp":
		return mode.IsLive() && (ch.Preimage["probe"] == "call" || ch.Preimage["probe"] == "bounding")
	}
	return false
}

func listedRows(p plan.Plan, mode plan.Mode, sub Object, results map[string]Resolution) Object {
	read := 0
	unproven, none, empty, locations := Array{}, Array{}, Array{}, Array{}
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
		matches := []plan.Check{}
		for _, ch := range p.Checks {
			if !listedRowCheck(ch, mode) {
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
		if len(matches) == 0 {
			continue
		}
		read++
		if declaration["rows"] == "none" {
			none = append(none, entry)
			continue
		}
		rows := object(declaration["rows"])
		modeName := "offline"
		if mode.IsLive() {
			modeName = "live"
		}
		location := object(rows[modeName])
		if location == nil {
			unproven = append(unproven, entry)
			continue
		}
		if reason := rows["may_be_empty"]; reason != nil {
			empty = append(empty, Object{"entry": entry, "reason": reason})
		}
		sort.Slice(matches, func(i, j int) bool { return matches[i].ID < matches[j].ID })
		counts := Array{}
		for _, ch := range matches {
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
		locations = append(locations, Object{"entry": entry, "location": location, "counts": counts})
	}
	return Object{"read": listedNumber(read), "unproven": unproven, "none": none, "may_be_empty": empty, "locations": locations}
}

// The plan retains the seed already read, even when the gate prevented a run.
func listedSeedHasContent(ch plan.Check) bool {
	seed := observe.HomeSnapshot{}
	for _, entry := range ch.Seed {
		if entry.Directory {
			continue
		}
		size := int64(len(entry.Data))
		if entry.Digest != "" {
			// A retained content digest distinguishes an empty file without rereading it.
			size = 0
			if entry.Digest != "e3b0c44298fc1c149afbf4c8996fb92427ae41e4649b934ca495991b7852b855" {
				size = 1
			}
		}
		seed.Entries = append(seed.Entries, observe.HomeEntry{Path: entry.Path, Kind: "file", Size: size})
	}
	store, ok := ch.Subject["store"].(string)
	if !ok {
		store = ""
	}
	books := []string{}
	for _, value := range array(ch.Subject["bookkeeping"]) {
		if name, ok := value.(string); ok {
			books = append(books, name)
		}
	}
	return observe.RefusalSeedFile(seed, store, books) != ""
}
