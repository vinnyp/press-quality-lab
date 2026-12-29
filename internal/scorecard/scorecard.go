// Package scorecard displays decided records without making decisions.
package scorecard

import (
	"fmt"
	"io"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

type object = strictjson.Object
type array = strictjson.Array

// printer is the only writer path. Escape is supplied by grade to keep one
// terminal policy without a dependency from presentation back to the pipeline.
type printer struct {
	writer io.Writer
	escape func(string) string
	err    error
}

func (p *printer) line(s string) {
	if p.err == nil {
		_, p.err = io.WriteString(p.writer, p.escape(s)+"\n")
	}
}
func obj(v any) object {
	o, ok := v.(object)
	if !ok {
		return nil
	}
	return o
}
func arr(v any) array {
	a, ok := v.(array)
	if !ok {
		return nil
	}
	return a
}
func text(v any) string {
	if v == nil {
		return "missing"
	}
	if s, ok := v.(string); ok {
		return s
	}
	return strings.TrimSuffix(string(strictjson.AppendValue(nil, v)), "\n")
}
func reason(o object) string {
	if o["reason"] == nil {
		return ""
	}
	return " reason=" + text(o["reason"])
}
func label(o object) string {
	if o["sub_label"] == nil {
		return ""
	}
	return " (" + text(o["sub_label"]) + ")"
}

// Render reads measurement facts only from doc. Display contains masked names
// copied before the evidence bound; faults are post-decision funnel events.
func Render(w io.Writer, doc object, display record.EvidenceCopy, escape func(string) string, faults []string, notes ...[]string) error {
	p := &printer{writer: w, escape: escape}
	output := obj(doc["judge_output"])
	verdict := obj(output["verdict"])
	word := verdict["plain"]
	if doc["request"] == "anchor" {
		word = obj(output["anchor"])["result"]
	}
	exit := text(doc["exit_code"])
	if len(faults) > 0 && doc["request"] == "anchor" {
		exit = "70"
	}
	rowNote := ""
	if rows := obj(obj(doc["listed"])["rows"]); rows != nil {
		rowNote = "; rows unproven: " + text(len(arr(rows["unproven"]))) + " of " + text(rows["read"])
	}
	p.line("pql " + text(doc["request"]) + ": " + text(word) + " (exit " + exit + ")" + label(verdict) + rowNote)
	if left := obj(doc["left_out"]); left != nil && text(left["count"]) != "0" {
		dimensions := func(v any) string {
			names := []string{}
			for _, name := range arr(v) {
				names = append(names, text(name))
			}
			if len(names) == 0 {
				return "none"
			}
			return strings.Join(names, ", ")
		}
		checks := " checks"
		if text(left["count"]) == "1" {
			checks = " check"
		}
		p.line("Not checked, because a command is declared remote: " + text(left["count"]) + checks + ". Passed: " + dimensions(left["passed"]) + ". Not checked: " + dimensions(left["not_checked"]) + ".")
	}
	for _, statement := range arr(doc["statements"]) {
		p.line(text(statement))
	}
	if rules := obj(doc["rules"]); rules != nil {
		line := "These rules are not approved: the build's commit is unknown."
		if rules["approved"] != nil {
			line = fmt.Sprintf("Rules: approved as %s (judge %s, conformance %s, steering %s). Built from commit %s.", text(rules["approved"]), text(obj(rules["judge"])["version"]), text(obj(rules["conformance"])["version"]), text(obj(rules["steering"])["version"]), text(rules["commit"]))
		} else if rules["reason"] == "no_match" {
			line = "These rules are not approved: they match no approved version. Built from commit " + text(rules["commit"]) + "."
		}
		p.line(line)
		for _, spec := range []struct{ key, label string }{{"judge", "Judge"}, {"conformance", "Conformance"}, {"steering", "Steering"}} {
			p.line(spec.label + " rules digest: " + text(obj(rules[spec.key])["digest"]))
		}
	}
	if doc["mode"] == "offline" {
		for _, value := range arr(obj(doc["left_out"])["checks"]) {
			check := obj(value)
			p.line("left out check: " + text(check["id"]) + " dimension=" + text(check["dimension"]) + " runbook=" + text(check["runbook"]) + " step=" + text(check["step"]) + " commands=" + text(check["commands"]))
		}
		for _, value := range arr(doc["unstated"]) {
			command := obj(value)
			p.line("unstated command: " + text(command["command"]) + " source=" + text(command["source"]))
		}
		for _, value := range arr(doc["unstated_calls"]) {
			call := obj(value)
			p.line("unstated call: " + text(call["command"]) + " matched=" + text(call["matched"]) + " help=" + text(call["help"]))
		}
	}
	if doc["mode"] == "live" || doc["mode"] == "replay" {
		live := obj(doc["live"])
		p.line("mode: " + text(doc["mode"]) + "; standing: none")
		renderLiveSummary(p, obj(live["summary"]))
		if live["grade_id"] != nil {
			p.line("grade id: " + text(live["grade_id"]))
		}
		for _, statement := range arr(live["statements"]) {
			p.line(text(statement))
		}
	}
	for _, group := range notes {
		for _, note := range group {
			p.line(note)
		}
	}
	for _, fault := range faults {
		p.line("exits 70: " + fault)
	}

	if own := obj(output["own_verdict"]); own != nil {
		p.line("own verdict: " + text(own["plain"]) + label(own))
	}
	if anchor := obj(output["anchor"]); anchor != nil && anchor["reason"] != nil {
		p.line("anchor reason: " + text(anchor["reason"]))
		for _, id := range arr(anchor["checks"]) {
			p.line("anchor check: " + text(id))
		}
	}
	p.line("scope: " + text(doc["scope"]))
	input := obj(doc["judge_input"])
	required := map[string]object{}
	evidence := map[string]object{}
	for _, v := range arr(input["required"]) {
		r := obj(v)
		required[text(r["id"])] = r
	}
	for _, v := range arr(input["evidence"]) {
		e := obj(v)
		evidence[text(e["check_id"])] = obj(e["observed"])
	}
	for id, values := range display {
		evidence[id] = obj(values.Observed)
	}
	action := func(id any, dimension any) {
		for _, v := range arr(doc["next_actions"]) {
			a := obj(v)
			if text(a["check_id"]) == text(id) && text(a["dimension"]) == text(dimension) {
				cause := text(a["cause"])
				if doc["mode"] == "offline" && (cause == "remote_effect_unstated" || cause == "real_home_changed") {
					p.line("  cause: " + cause)
				}
				p.line("  next action: " + text(a["action"]))
			}
		}
	}
	listed := func(c object) bool {
		return evidence[text(c["id"])]["unasserted_4xx"] == true || c["result"] == "not_run" || c["result"] == "unobserved" || c["result"] == "failed" || c["result"] == "failed_expected"
	}
	showCheck := func(c object) {
		id := text(c["id"])
		p.line("  check " + id + ": " + checkWord(c["result"]) + reason(c))
		if c["result"] == "not_run" {
			return
		}
		action(c["id"], nil)
		for _, detail := range display[id].Scorecard {
			p.line("  " + detail)
		}
		for _, value := range arr(obj(doc["live"])["causes"]) {
			cause := obj(value)
			if text(cause["check_id"]) == id {
				p.line("  cause: " + text(cause["cause"]))
				if cause["exchange"] != nil {
					p.line("  exchange: " + text(cause["exchange"]))
				}
			}
		}
		observed := evidence[id]
		if observed["unasserted_4xx"] == true {
			p.line("  next action: An answered 4xx ended a request this step sent, and no request assertion of the step compares that request or one before it, so the check was judged. If the API's data differs from what the check expects, add a request assertion that pins that request (QL46), or, for the sync's run, pin its `requests` (QL52); for any other generated probe, check its declared live arguments.")
		}
		invocations := arr(observed["invocations"])
		if len(invocations) == 0 && observed["discovery"] == nil {
			p.line("    probe: " + text(observed["probe"]))
		}
		for i, v := range invocations {
			inv := obj(v)
			p.line("    invocation: words=" + text(inv["words"]) + " runbook=" + text(inv["runbook"]) + " step=" + text(inv["step"]) + " computation=" + text(inv["computation"]))
			if inv["computation"] != nil {
				streams := arr(observed["streams"])
				if i < len(streams) {
					stderr := obj(obj(streams[i])["stderr"])
					p.line("    computation stderr: " + text(stderr["head"]))
					if stderr["cut"] == true {
						p.line("    computation stderr was cut")
					}
				} else {
					p.line("    computation stderr: missing")
				}
			}
		}
	}
	shown := map[int]bool{}
	for _, v := range arr(output["dimensions"]) {
		d := obj(v)
		p.line("dimension " + text(d["dimension"]) + ": " + checkWord(d["state"]) + reason(d))
		action(nil, d["dimension"])
		for i, v := range arr(output["checks"]) {
			c := obj(v)
			if text(required[text(c["id"])]["dimension"]) != text(d["dimension"]) {
				continue
			}
			if d["dimension"] == "tool-description-efficacy" && c["detail"] != nil {
				p.line("  comparison word " + text(c["id"]) + ": " + text(c["detail"]))
			}
			if listed(c) {
				showCheck(c)
				shown[i] = true
			}
		}
	}
	// Missing metadata cannot hide a failed check.
	for i, v := range arr(output["checks"]) {
		c := obj(v)
		if listed(c) && !shown[i] {
			showCheck(c)
		}
	}
	counts := map[string]int{}
	for _, v := range arr(output["checks"]) {
		c := obj(v)
		if c["result"] != "out_of_scope" {
			counts[text(c["result"])]++
		}
	}
	p.line(fmt.Sprintf("held checks: %d", counts["held_crediting"]+counts["held_non_crediting"]))
	p.line(fmt.Sprintf("check results: unobserved=%d failed=%d failed_expected=%d held_crediting=%d held_non_crediting=%d", counts["unobserved"], counts["failed"], counts["failed_expected"], counts["held_crediting"], counts["held_non_crediting"]))
	if counts["not_run"] > 0 {
		p.line(fmt.Sprintf("not checked checks: %d", counts["not_run"]))
	}
	p.line("counts: xfail=" + text(obj(output["counts"])["xfail"]) + " xpass=" + text(obj(output["counts"])["xpass"]))
	renderListed(p, obj(doc["listed"]))
	// Iterate stored evidence order, never the display map's iteration order.
	for _, v := range arr(input["evidence"]) {
		observed := evidence[text(obj(v)["check_id"])]
		if scan := obj(observed["key_leak"]); scan != nil {
			if scan["key_file"] != "" {
				p.line("key file: " + text(scan["key_file"]))
			}
			for _, v := range arr(scan["exempt_shapes"]) {
				p.line("response or seed supplied shape: " + text(obj(v)["place"]))
			}
			for _, v := range arr(scan["leaks"]) {
				p.line("credential leak: " + text(obj(v)["place"]) + " (" + text(obj(v)["encoding"]) + ")")
			}
			for _, v := range arr(scan["missing_read_credentials"]) {
				p.line("credential without read proof: " + text(v))
			}
			for _, v := range arr(scan["short"]) {
				p.line("credential below detection floor: " + text(v))
			}
			p.line("Writes outside the scanned places are unseen.")
		}
		if discovery := obj(observed["discovery"]); discovery != nil {
			if discovery["ran"] == false {
				p.line("discovery did not run")
			} else {
				p.line("discovery: found=" + text(discovery["found_count"]) + " declared=" + text(discovery["declared_count"]))
				for _, kind := range []string{"found", "missing", "undeclared"} {
					for _, name := range arr(discovery[kind+"_names"]) {
						p.line("  " + kind + " command: " + text(name))
					}
				}
				p.line("undeclared count: " + text(discovery["undeclared_count"]))
				if discovery["found_cut"] == true {
					p.line("found names preview was cut")
				}
				if discovery["undeclared_cut"] == true {
					p.line(fmt.Sprintf("undeclared names shown: %d of %s; remaining names counted but not named", len(arr(discovery["undeclared_names"])), text(discovery["undeclared_count"])))
				}
				if discovery["request_bound_reached"] == true {
					p.line("discovery request bound reached")
				}
				if discovery["depth_bound_reached"] == true {
					p.line("discovery depth bound reached")
				}
			}
		}
		for _, location := range arr(observed["placeholders"]) {
			p.line("placeholder: " + text(location))
		}
	}
	for i, v := range arr(doc["offline_settings"]) {
		setting := obj(v)
		p.line(fmt.Sprintf("offline setting %d: applies_to=%s args=%s env_names=%s", i+1, text(setting["applies_to"]), text(setting["args"]), text(setting["env_names"])))
	}
	p.line("bookkeeping excluded: .pql-tmp")
	for _, path := range arr(doc["bookkeeping_excluded"]) {
		p.line("bookkeeping excluded: " + text(path))
	}
	for _, v := range arr(input["evidence"]) {
		observed := evidence[text(obj(v)["check_id"])]
		if path, ok := observed["store"].(string); ok {
			for _, suffix := range []string{"-shm", "-wal (when empty)", "-journal (when empty)"} {
				p.line("bookkeeping excluded: " + path + suffix)
			}
		}
	}
	p.line("Directories on the way to bookkeeping paths are also left out.")
	shortNames := map[string]bool{}
	for _, v := range arr(input["evidence"]) {
		for _, name := range arr(evidence[text(obj(v)["check_id"])]["short_env_names"]) {
			if shortNames[text(name)] {
				continue
			}
			shortNames[text(name)] = true
			p.line(text(name) + ": not masked: shorter than 8 bytes")
		}
	}
	comparison := obj(output["comparison"])
	if comparison["rule"] == "B1" {
		p.line("no baseline for this scope")
	} else if comparison != nil {
		p.line("comparison: " + text(comparison["result"]))
		for _, v := range arr(comparison["entries"]) {
			e := obj(v)
			p.line("  comparison entry: " + text(e["check_id"]) + " " + text(e["class"]) + " " + text(e["rule"]))
		}
		for _, v := range arr(comparison["new"]) {
			p.line("  new check: " + text(v))
		}
		if comparison["next_action"] != nil {
			p.line("  next action: " + text(comparison["next_action"]))
		}
	} else if doc["request"] != "anchor" {
		p.line("comparison: missing")
	}
	return p.err
}

// renderLiveSummary displays the stored counts in their specified list order.
// The judge and relay own these measurements; presentation never tallies them.
func renderLiveSummary(p *printer, summary object) {
	if summary == nil {
		return
	}
	authored := obj(summary["authored"])
	p.line("authored checks: judged=" + text(authored["judged"]) + " not_measured=" + text(authored["not_measured"]))
	for _, value := range arr(summary["families"]) {
		row := obj(value)
		p.line("family " + text(row["family"]) + ": judged=" + text(row["judged"]) + " not_measured=" + text(row["not_measured"]))
	}
	for _, value := range arr(summary["behaviours"]) {
		row := obj(value)
		p.line("behaviour " + text(row["behaviour"]) + ": qualifying=" + text(row["qualifying"]) + " judged=" + text(row["judged"]))
	}
	for _, value := range arr(summary["exchanges"]) {
		row := obj(value)
		p.line("exchanges " + text(row["class"]) + ": count=" + text(row["count"]))
	}
	for _, value := range arr(summary["refusals"]) {
		row := obj(value)
		p.line("refusals " + text(row["rule"]) + ": count=" + text(row["count"]))
	}
	p.line("refusals not kept: " + text(summary["refusals_not_kept"]))
	if cost := obj(summary["cost_report"]); cost != nil {
		for _, v := range arr(cost["calls"]) {
			row := obj(v)
			p.line("calls " + text(row["target"]) + ": calls=" + text(row["calls"]) + " cost=" + text(row["cost"]))
		}
		for _, v := range arr(cost["overruns"]) {
			row := obj(v)
			p.line("overrun " + text(row["target"]) + ": calls=" + text(row["calls_over"]) + " cost=" + text(row["cost_over"]))
		}
		p.line("total calls: " + text(cost["total_calls"]) + "; total cost: " + text(cost["total_cost"]))
		p.line("Calls bypassing the base URL were not counted.")
	}
}

func checkWord(v any) string {
	if v == "not_run" || v == "NOT-CHECKED" {
		return "not checked"
	}
	return text(v)
}
