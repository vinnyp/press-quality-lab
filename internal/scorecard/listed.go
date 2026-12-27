package scorecard

import (
	"strconv"
	"strings"
)

// renderListed shows every fact of QE25 once. A list keeps the stored order.
func renderListed(p *printer, listed object) {
	renderListedProbes(p, obj(listed["probes"]))
	renderListedRefusals(p, obj(listed["refusals"]))
	renderListedRows(p, obj(listed["rows"]))
	renderListedHints(p, obj(listed["hints"]))
	renderListedExclusions(p, obj(listed["exclusions"]))
	if masks := obj(listed["masks"]); masks != nil {
		for _, name := range []string{"guarded", "marked"} {
			p.line("replay masks " + name + ": " + strconv.Itoa(len(arr(masks[name]))))
			for _, v := range arr(masks[name]) {
				check := obj(v)
				p.line("  check " + text(check["check_id"]) + ": exchange=" + text(check["exchange"]) + "; live outcome=" + text(check["live_outcome"]))
				if check["next_action"] != nil {
					p.line("    " + text(check["next_action"]))
				}
			}
		}
	}
	if listed["stdin"] != nil {
		p.line("commands with a standard input: " + strconv.Itoa(len(arr(listed["stdin"]))))
		for _, raw := range arr(listed["stdin"]) {
			input := obj(raw)
			name := words(input["words"])
			if len(arr(input["words"])) == 0 {
				name = "bare binary"
			}
			p.line("standard input: " + name + ": " + text(input["bytes"]) + " bytes; short part: " + answer(input["short_part"]))
			if input["short_part"] == true {
				p.line("  a part shorter than 8 bytes is not masked")
			}
		}
	}
}

func renderListedProbes(p *printer, probes object) {
	if probes == nil {
		return
	}
	missed := obj(probes["not_measured"])
	p.line("argument probes: safe commands=" + text(probes["safe_commands"]) + "; store_backed=" + answer(probes["store_backed"]))
	p.line("  unknown flag: checks=" + text(probes["unknown_flag"]) + " not measured=" + count(missed["unknown_flag"]))
	p.line("  long argument: checks=" + text(probes["long_argument"]) + " not measured=" + count(missed["long_argument"]))
	if probes["store_backed"] != true {
		p.line("  No command was probed, because the file does not say that the CLI is store-backed.")
	}
	for _, v := range arr(probes["opt_outs"]) {
		out := obj(v)
		p.line("  opted out: " + entryName(out) + " from " + text(out["probe"]) + ": " + text(out["reason"]))
	}
}

// count prints a count, or that no check was decided when there is none.
func count(v any) string {
	if v == nil {
		return "no check was decided"
	}
	return text(v)
}

func renderListedRefusals(p *printer, refusals object) {
	if refusals == nil {
		return
	}
	checks := arr(refusals["checks"])
	previews := 0
	for _, v := range checks {
		if obj(v)["kind"] == "preview" {
			previews++
		}
	}
	p.line("refusals=" + strconv.Itoa(len(checks)-previews) + "; previews=" + text(refusals["previews"]))
	p.line("refusal checks: " + strconv.Itoa(len(checks)) + " of " + text(refusals["destructive_commands"]) + " destructive commands")
	for _, v := range arr(refusals["without"]) {
		p.line("  no refusal check: " + words(v))
	}
	for _, v := range checks {
		check := obj(v)
		confirm := obj(check["confirm"])
		read := "none"
		if back := obj(check["read_back"]); back != nil {
			read = entryName(back)
			if len(arr(back["args"])) > 0 {
				read += " " + words(back["args"])
			}
		}
		p.line("  " + text(check["kind"]) + " check " + text(check["check_id"]) + ": " + words(check["words"]))
		p.line("    arguments: " + words(check["args"]) + "; confirmation: " + words(confirm["args"]) + " at " + text(confirm["position"]))
		p.line("    declared text: " + text(check["text"]))
		p.line("    environment names: " + words(check["env_names"]) + "; read-back: " + read)
		p.line("    seed has content: " + answer(check["seed_has_content"]) + "; unconfirmed call changed the store's bytes: " + answer(check["store_bytes_changed"]))
		p.line("    confirmed call: killed by the confinement: " + answer(check["confirmed_killed"]) + "; removed a supplied file: " + answer(check["confirmed_removed_file"]) + "; read-back differed: " + answer(check["read_back_differed"]))
		p.line("    held on the kill alone: " + answer(check["remote_effect_not_seen"]))
		for _, path := range arr(check["changed_paths"]) {
			p.line("    changed by the unconfirmed call: " + text(path))
		}
		if check["remote_effect_not_seen"] == true {
			p.line("    The remote effect was not seen.")
			p.line("    The read-back (" + read + ") was not shown to see what the delete removes.")
		}
		if check["seed_has_content"] == false {
			p.line("    No local comparison was made.")
		}
	}
}

func renderListedRows(p *printer, rows object) {
	if rows == nil {
		return
	}
	p.line("rows: commands and tools read=" + text(rows["read"]) + " unproven=" + strconv.Itoa(len(arr(rows["unproven"]))))
	for _, v := range arr(rows["unproven"]) {
		p.line("  unproven: " + entryName(v))
	}
	for _, v := range arr(rows["none"]) {
		p.line("  declares no rows: " + entryName(v))
	}
	for _, v := range arr(rows["may_be_empty"]) {
		p.line("  may be empty: " + entryName(obj(v)["entry"]) + " " + text(obj(v)["description"]) + ": " + text(obj(v)["reason"]) + "; inherited=" + answer(obj(v)["inherited"]))
	}
	for _, v := range arr(rows["locations"]) {
		used := obj(v)
		location := obj(used["location"])
		line := "  rows of " + entryName(used["entry"]) + " " + text(used["description"]) + ": format=" + text(location["format"]) + " pointer=" + strconv.Quote(text(location["pointer"]))
		if location["source"] != nil {
			line += " source=" + text(location["source"])
		}
		if location["single_record"] != nil {
			line += " single_record=" + answer(location["single_record"])
		}
		if location["item"] != nil {
			line += " item=" + text(location["item"])
		}
		if location["may_be_empty"] != nil {
			line += " may_be_empty=" + text(location["may_be_empty"])
		}
		p.line(line)
		for _, v := range arr(used["counts"]) {
			rowCount := obj(v)
			p.line("    check " + text(rowCount["check_id"]) + " run " + text(rowCount["run"]) + ": rows=" + text(rowCount["rows"]))
		}
	}
	for _, v := range arr(rows["unused"]) {
		unused := obj(v)
		p.line("  unused store description: " + entryName(unused["entry"]) + ": " + text(unused["reason"]))
	}
}

func renderListedHints(p *printer, hints object) {
	if hints == nil {
		return
	}
	p.line("MCP hints: writers compared=" + text(hints["writers_compared"]) + "; destructive compared=" + text(hints["destructive_compared"]))
	for _, v := range arr(hints["tools"]) {
		tool := obj(v)
		destructive := "not declared"
		if tool["destructive"] != nil {
			destructive = answer(tool["destructive"])
		}
		p.line("  tool " + text(tool["tool"]) + ": declared remote_effect=" + text(tool["remote_effect"]) + " destructive=" + destructive + "; served readOnlyHint=" + answer(tool["read_only_hint"]) + " destructiveHint=" + answer(tool["destructive_hint"]) + "; contradicts the file: " + answer(tool["contradicts"]))
	}
}

func renderListedExclusions(p *printer, exclusions object) {
	if exclusions == nil {
		return
	}
	p.line("live entries run: " + text(exclusions["ran"]) + " of " + text(exclusions["declared"]))
	for _, v := range arr(exclusions["entries"]) {
		entry := obj(v)
		p.line("  must not run live: " + entryName(entry["entry"]) + ": " + text(entry["reason"]))
		for _, v := range arr(entry["checks"]) {
			check := obj(v)
			name := "authored"
			if check["family"] != nil {
				name = text(check["family"])
			}
			if check["probe"] != nil {
				name += " " + text(check["probe"])
			}
			p.line("    removed check: " + name + " (" + text(check["dimension"]) + ")")
		}
		for _, runbook := range arr(entry["runbooks"]) {
			p.line("    removed runbook: " + text(runbook))
		}
	}
	for _, dimension := range arr(exclusions["gaps"]) {
		p.line("  exclusion gap: " + text(dimension))
	}
	for _, tool := range arr(exclusions["destructive_tools"]) {
		p.line("  destructive tool outside the scope: " + text(tool))
	}
}

// answer writes a yes-or-no fact; null means that the grade could not know it.
func answer(v any) string {
	switch v {
	case nil:
		return "not known"
	case true:
		return "yes"
	case false:
		return "no"
	}
	return text(v)
}

// words joins a list of words so that each can still be told apart.
func words(v any) string {
	list := arr(v)
	if len(list) == 0 {
		return "none"
	}
	out := make([]string, len(list))
	for i, item := range list {
		out[i] = text(item)
		if out[i] == "" || strings.ContainsAny(out[i], " \t\r\n\"") {
			out[i] = strconv.Quote(out[i])
		}
	}
	return strings.Join(out, " ")
}

func entryName(v any) string {
	entry := obj(v)
	var out []string
	if entry["words"] != nil {
		name := words(entry["words"])
		if name == "none" {
			name = "the bare command"
		}
		out = append(out, name)
	}
	if entry["tool"] != nil {
		out = append(out, "tool "+text(entry["tool"]))
	}
	return strings.Join(out, " ")
}
