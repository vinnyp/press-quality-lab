package scorecard

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// fieldLine is one line of the scorecard and the machine fields it shows. A path
// ending in # is a list whose length is shown; one starting with ~ is a fact the
// line states in words, so only the field's presence is checked.
type fieldLine struct {
	line  string
	paths string
}

func reportSchemas(t *testing.T) map[string]object {
	t.Helper()
	roots := map[string]object{}
	for _, name := range []string{"json-report.schema.json", "record.schema.json", "subject-file.schema.json"} {
		raw, err := os.ReadFile(filepath.Join("../..", kitpath.Current, "schema", name))
		if err != nil {
			t.Fatal(err)
		}
		var root map[string]any
		if err := json.Unmarshal(raw, &root); err != nil {
			t.Fatal(err)
		}
		roots[name] = schemaObject(root)
	}
	return roots
}

// schemaHolds reports whether the schema defines a field at the path.
func schemaHolds(roots map[string]object, file string, schema object, path []string) bool {
	if schema == nil {
		return false
	}
	if ref, ok := schema["$ref"].(string); ok {
		name, pointer, _ := strings.Cut(ref, "#")
		if name == "" {
			name = file
		}
		target := roots[name]
		for _, part := range strings.Split(strings.TrimPrefix(pointer, "/"), "/") {
			target = obj(target[part])
		}
		return schemaHolds(roots, name, target, path)
	}
	for _, choice := range arr(schema["oneOf"]) {
		if schemaHolds(roots, file, obj(choice), path) {
			return true
		}
	}
	if len(path) == 0 {
		return schema["oneOf"] == nil
	}
	if _, err := strconv.Atoi(path[0]); err == nil {
		return schemaHolds(roots, file, obj(schema["items"]), path[1:])
	}
	return schemaHolds(roots, file, obj(obj(schema["properties"])[path[0]]), path[1:])
}

// shownAs is how a reader sees a field's value in a line.
func shownAs(v any) string {
	switch value := v.(type) {
	case nil:
		return ""
	case bool:
		if value {
			return "yes"
		}
		return "no"
	case int:
		return strconv.Itoa(value)
	case string:
		return value
	case array:
		var out []string
		for _, item := range value {
			out = append(out, shownAs(item))
		}
		return strings.Join(out, " ")
	}
	return "unsupported value"
}

// checkFieldLines requires the lines shown to be exactly the table's, and every
// field of the table to be in the schema and in the document with the value shown.
func checkFieldLines(t *testing.T, shown []string, rows []fieldLine, document object, schemaFile string) {
	t.Helper()
	var want []string
	for _, row := range rows {
		want = append(want, row.line)
	}
	if !reflect.DeepEqual(shown, want) {
		t.Fatalf("lines without a stated field, or fields without a line:\n%s\nwant\n%s", strings.Join(shown, "\n"), strings.Join(want, "\n"))
	}
	roots := reportSchemas(t)
	for _, row := range rows {
		if row.paths == "" {
			t.Errorf("no field for %q", row.line)
		}
		for _, name := range strings.Fields(row.paths) {
			path := strings.Split(strings.Trim(name, "~#"), ".")
			if !schemaHolds(roots, schemaFile, roots[schemaFile], path) {
				t.Errorf("%q: %s has no field %s", row.line, schemaFile, name)
				continue
			}
			var value any = document
			for _, step := range path {
				if at, err := strconv.Atoi(step); err == nil {
					if at >= len(arr(value)) {
						t.Fatalf("%s: no item in the document", name)
					}
					value = arr(value)[at]
					continue
				}
				member, present := obj(value)[step]
				if !present {
					t.Fatalf("%s: not in the document", name)
				}
				value = member
			}
			if strings.HasSuffix(name, "#") {
				value = len(arr(value))
			}
			if !strings.HasPrefix(name, "~") && !strings.Contains(row.line, shownAs(value)) {
				t.Errorf("%q does not show %s = %q", row.line, name, shownAs(value))
			}
		}
	}
}

func shownLines(t *testing.T, render func(*printer)) []string {
	t.Helper()
	var out bytes.Buffer
	p := &printer{writer: &out, escape: func(s string) string { return s }}
	render(p)
	if p.err != nil {
		t.Fatal(p.err)
	}
	return strings.Split(strings.TrimSuffix(out.String(), "\n"), "\n")
}

// QE25, QE12: every list and count the scorecard shows is a field of the --json
// report, with the value shown.
func TestScorecardListsHaveReportFields(t *testing.T) {
	entry := func(name string) object { return object{"words": array{name}} }
	id := func(letter string) string { return strings.Repeat(letter, 64) }
	listed := object{
		"probes": object{"safe_commands": 13, "unknown_flag": 12, "long_argument": 11, "not_measured": object{"unknown_flag": 7, "long_argument": 6}, "store_backed": true,
			"opt_outs": array{object{"words": array{"read"}, "probe": "long_argument", "reason": "Reads a file name."}}},
		"refusals": object{"destructive_commands": 5, "previews": 1, "without": array{array{"wipe"}}, "checks": array{object{
			"check_id": id("a"), "words": array{"erase"}, "args": array{"--id"}, "env_names": array{"SYNTHETIC_MODE"}, "kind": "preview", "text": "would remove", "confirm": object{"args": array{"--yes"}, "position": "end"},
			"read_back": object{"words": array{"show"}, "args": array{"--all"}}, "seed_has_content": false, "store_bytes_changed": true, "confirmed_killed": true, "confirmed_removed_file": false, "read_back_differed": false, "changed_paths": array{"data.json"}, "remote_effect_not_seen": true}}},
		"rows": object{"read": 9, "unproven": array{entry("bare")}, "none": array{entry("version")},
			"may_be_empty": array{object{"entry": entry("read"), "description": "offline", "reason": "The account may be empty.", "inherited": true}},
			"locations": array{object{"entry": object{"tool": "read_rows"}, "description": "live", "location": object{"format": "json", "pointer": "/items", "source": "text", "item": 3, "may_be_empty": "Nothing new."},
				"counts": array{object{"check_id": id("b"), "run": 2, "rows": 17}}}},
			"unused": array{object{"entry": entry("search"), "reason": "no_store_label"}}},
		"hints": object{"writers_compared": 4, "destructive_compared": 3, "tools": array{object{"tool": "erase_rows", "remote_effect": "writes", "destructive": true, "read_only_hint": "missing", "destructive_hint": false, "contradicts": true}}},
		"exclusions": object{"declared": 8, "ran": 2, "gaps": array{"bounding"}, "destructive_tools": array{"drop_rows"}, "entries": array{object{"entry": entry("pay"), "reason": "Costs money.", "runbooks": array{"payment"},
			"checks": array{object{"family": "error_path", "probe": "key_unset", "dimension": "graceful-failure"}}}}},
		"masks": object{"guarded": array{object{"check_id": id("c"), "exchange": "first exchange", "live_outcome": "held"}},
			"marked": array{object{"check_id": id("d"), "exchange": "second exchange", "live_outcome": "not_held", "next_action": "This check was also red in the live grade."}}},
		"stdin": array{object{"words": array{"read"}, "bytes": 21, "short_part": true}},
	}
	rows := []fieldLine{
		{"argument probes: safe commands=13; store_backed=yes", "probes.safe_commands probes.store_backed"},
		{"  unknown flag: checks=12 not measured=7", "probes.unknown_flag probes.not_measured.unknown_flag"},
		{"  long argument: checks=11 not measured=6", "probes.long_argument probes.not_measured.long_argument"},
		{"  opted out: read from long_argument: Reads a file name.", "probes.opt_outs.0.words probes.opt_outs.0.probe probes.opt_outs.0.reason"},
		{"refusals=0; previews=1", "~refusals.checks refusals.previews"},
		{"refusal checks: 1 of 5 destructive commands", "refusals.checks# refusals.destructive_commands"},
		{"  no refusal check: wipe", "refusals.without.0"},
		{"  preview check " + id("a") + ": erase", "refusals.checks.0.kind refusals.checks.0.check_id refusals.checks.0.words"},
		{"    arguments: --id; confirmation: --yes at end", "refusals.checks.0.args refusals.checks.0.confirm.args refusals.checks.0.confirm.position"},
		{"    declared text: would remove", "refusals.checks.0.text"},
		{"    environment names: SYNTHETIC_MODE; read-back: show --all", "refusals.checks.0.env_names refusals.checks.0.read_back.words refusals.checks.0.read_back.args"},
		{"    seed has content: no; unconfirmed call changed the store's bytes: yes", "refusals.checks.0.seed_has_content refusals.checks.0.store_bytes_changed"},
		{"    confirmed call: killed by the confinement: yes; removed a supplied file: no; read-back differed: no", "refusals.checks.0.confirmed_killed refusals.checks.0.confirmed_removed_file refusals.checks.0.read_back_differed"},
		{"    held on the kill alone: yes", "refusals.checks.0.remote_effect_not_seen"},
		{"    changed by the unconfirmed call: data.json", "refusals.checks.0.changed_paths.0"},
		{"    The remote effect was not seen.", "~refusals.checks.0.remote_effect_not_seen"},
		{"    The read-back (show --all) was not shown to see what the delete removes.", "~refusals.checks.0.remote_effect_not_seen refusals.checks.0.read_back.words"},
		{"    No local comparison was made.", "~refusals.checks.0.seed_has_content"},
		{"rows: commands and tools read=9 unproven=1", "rows.read rows.unproven#"},
		{"  unproven: bare", "rows.unproven.0.words"},
		{"  declares no rows: version", "rows.none.0.words"},
		{"  may be empty: read offline: The account may be empty.; inherited=yes", "rows.may_be_empty.0.entry.words rows.may_be_empty.0.description rows.may_be_empty.0.reason rows.may_be_empty.0.inherited"},
		{`  rows of tool read_rows live: format=json pointer="/items" source=text item=3 may_be_empty=Nothing new.`, "rows.locations.0.entry.tool rows.locations.0.description rows.locations.0.location.format rows.locations.0.location.pointer rows.locations.0.location.source rows.locations.0.location.item rows.locations.0.location.may_be_empty"},
		{"    check " + id("b") + " run 2: rows=17", "rows.locations.0.counts.0.check_id rows.locations.0.counts.0.run rows.locations.0.counts.0.rows"},
		{"  unused store description: search: no_store_label", "rows.unused.0.entry.words rows.unused.0.reason"},
		{"MCP hints: writers compared=4; destructive compared=3", "hints.writers_compared hints.destructive_compared"},
		{"  tool erase_rows: declared remote_effect=writes destructive=yes; served readOnlyHint=missing destructiveHint=no; contradicts the file: yes", "hints.tools.0.tool hints.tools.0.remote_effect hints.tools.0.destructive hints.tools.0.read_only_hint hints.tools.0.destructive_hint hints.tools.0.contradicts"},
		{"live entries run: 2 of 8", "exclusions.ran exclusions.declared"},
		{"  must not run live: pay: Costs money.", "exclusions.entries.0.entry.words exclusions.entries.0.reason"},
		{"    removed check: error_path key_unset (graceful-failure)", "exclusions.entries.0.checks.0.family exclusions.entries.0.checks.0.probe exclusions.entries.0.checks.0.dimension"},
		{"    removed runbook: payment", "exclusions.entries.0.runbooks.0"},
		{"  exclusion gap: bounding", "exclusions.gaps.0"},
		{"  destructive tool outside the scope: drop_rows", "exclusions.destructive_tools.0"},
		{"replay masks guarded: 1", "masks.guarded#"},
		{"  check " + id("c") + ": exchange=first exchange; live outcome=held", "masks.guarded.0.check_id masks.guarded.0.exchange masks.guarded.0.live_outcome"},
		{"replay masks marked: 1", "masks.marked#"},
		{"  check " + id("d") + ": exchange=second exchange; live outcome=not_held", "masks.marked.0.check_id masks.marked.0.exchange masks.marked.0.live_outcome"},
		{"    This check was also red in the live grade.", "masks.marked.0.next_action"},
		{"commands with a standard input: 1", "stdin#"},
		{"standard input: read: 21 bytes; short part: yes", "stdin.0.words stdin.0.bytes stdin.0.short_part"},
		{"  a part shorter than 8 bytes is not masked", "~stdin.0.short_part"},
	}
	for i := range rows {
		paths := strings.Fields(rows[i].paths)
		for j, path := range paths {
			paths[j] = "listed." + path
			if strings.HasPrefix(path, "~") {
				paths[j] = "~listed." + path[1:]
			}
		}
		rows[i].paths = strings.Join(paths, " ")
	}
	t.Run("listed", func(t *testing.T) {
		checkFieldLines(t, shownLines(t, func(p *printer) { renderListed(p, listed) }), rows, object{"listed": listed}, "json-report.schema.json")
	})
	t.Run("headline", func(t *testing.T) {
		var out bytes.Buffer
		if err := Render(&out, object{"request": "grade", "exit_code": 0, "judge_output": object{"verdict": object{"plain": "pass"}}, "listed": listed}, nil, func(s string) string { return s }, nil); err != nil {
			t.Fatal(err)
		}
		first := strings.SplitN(out.String(), "\n", 2)[:1]
		checkFieldLines(t, first, []fieldLine{{"pql grade: pass (exit 0); rows unproven: 1 of 9", "listed.rows.unproven# listed.rows.read"}}, object{"listed": listed}, "json-report.schema.json")
	})
	t.Run("summary", func(t *testing.T) {
		summary := object{
			"authored": object{"judged": 11, "not_measured": 12}, "families": array{object{"family": "sync", "judged": 13, "not_measured": 14}},
			"behaviours": array{object{"behaviour": "pagination", "qualifying": 15, "judged": 16}}, "exchanges": array{object{"class": "answered", "count": 17}},
			"refusals": array{object{"rule": "QL33", "count": 18}}, "refusals_not_kept": 19,
			"cost_report": object{"calls": array{object{"target": "read", "calls": 21, "cost": "2.1"}}, "overruns": array{object{"target": "read", "calls_over": 22, "cost_over": "2.2"}}, "total_calls": 23, "total_cost": "2.3", "bypass_counted": false},
		}
		checkFieldLines(t, shownLines(t, func(p *printer) { renderLiveSummary(p, summary) }), []fieldLine{
			{"authored checks: judged=11 not_measured=12", "live.summary.authored.judged live.summary.authored.not_measured"},
			{"family sync: judged=13 not_measured=14", "live.summary.families.0.family live.summary.families.0.judged live.summary.families.0.not_measured"},
			{"behaviour pagination: qualifying=15 judged=16", "live.summary.behaviours.0.behaviour live.summary.behaviours.0.qualifying live.summary.behaviours.0.judged"},
			{"exchanges answered: count=17", "live.summary.exchanges.0.class live.summary.exchanges.0.count"},
			{"refusals QL33: count=18", "live.summary.refusals.0.rule live.summary.refusals.0.count"},
			{"refusals not kept: 19", "live.summary.refusals_not_kept"},
			{"calls read: calls=21 cost=2.1", "live.summary.cost_report.calls.0.target live.summary.cost_report.calls.0.calls live.summary.cost_report.calls.0.cost"},
			{"overrun read: calls=22 cost=2.2", "live.summary.cost_report.overruns.0.target live.summary.cost_report.overruns.0.calls_over live.summary.cost_report.overruns.0.cost_over"},
			{"total calls: 23; total cost: 2.3", "live.summary.cost_report.total_calls live.summary.cost_report.total_cost"},
			{"Calls bypassing the base URL were not counted.", "~live.summary.cost_report.bypass_counted"},
		}, object{"live": object{"summary": summary}}, "json-report.schema.json")
	})
}

// QE12, QE24, QL40: a cause the scorecard shows is a field of the stored record,
// offline beside its next action and live beside its exchange.
func TestScorecardCausesHaveRecordFields(t *testing.T) {
	for _, row := range []struct {
		name  string
		doc   object
		lines []fieldLine
	}{
		{"offline", object{"mode": "offline", "next_actions": array{object{"check_id": "a", "dimension": nil, "reason": "network_unverifiable", "cause": "confined_kill", "action": "Cause: confined_kill. The confinement ended the subject."}}}, []fieldLine{
			{"  next action: Cause: confined_kill. The confinement ended the subject.", "next_actions.0.cause next_actions.0.action"},
		}},
		{"replay", object{"mode": "replay", "live": object{"causes": array{object{"check_id": "a", "cause": "recorded_body_broken", "exchange": "first exchange"}}}, "next_actions": array{object{"check_id": "a", "dimension": nil, "reason": "input_missing", "cause": "recorded_body_broken", "action": "Record again."}}}, []fieldLine{
			{"  next action: Record again.", "next_actions.0.action"},
			{"  cause: recorded_body_broken", "live.causes.0.cause next_actions.0.cause"},
			{"  exchange: first exchange", "live.causes.0.exchange"},
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			row.doc["request"] = "grade"
			row.doc["judge_output"] = object{"checks": array{object{"id": "a", "result": "unobserved"}}}
			var out bytes.Buffer
			if err := Render(&out, row.doc, nil, func(s string) string { return s }, nil); err != nil {
				t.Fatal(err)
			}
			var shown []string
			for _, line := range strings.Split(out.String(), "\n") {
				if strings.HasPrefix(line, "  cause: ") || strings.HasPrefix(line, "  exchange: ") || strings.HasPrefix(line, "  next action: ") {
					shown = append(shown, line)
				}
			}
			checkFieldLines(t, shown, row.lines, row.doc, "record.schema.json")
		})
	}
}
