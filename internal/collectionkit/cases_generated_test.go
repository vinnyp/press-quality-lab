package collectionkit

import (
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func corpusClause(text, rule string) string {
	_, rest, ok := strings.Cut(text, "- **"+rule+".")
	if !ok {
		return ""
	}
	rest, _, _ = strings.Cut(rest, "\n- **Q")
	return rest
}

func corpusGeneratedTags(rules, contract, live string) map[string]bool {
	tags := map[string]bool{}
	for _, rule := range []string{"QP16", "QP17", "QP18", "QP21", "QL66"} {
		text := rules
		if rule == "QL66" {
			text = live
		}
		clause := corpusClause(text, rule)
		for _, match := range regexp.MustCompile(`(?m)^  ([0-9]+)\. `).FindAllStringSubmatch(clause, -1) {
			tags["row:"+rule+"."+match[1]] = true
		}
		for _, match := range regexp.MustCompile(`(?m)^  \| ([0-9]+) \|`).FindAllStringSubmatch(clause, -1) {
			tags["row:"+rule+"."+match[1]] = true
		}
	}
	for _, source := range []struct{ text, rule string }{{contract, "QE24"}, {live, "QL40"}} {
		for _, row := range corpusRows(corpusClause(source.text, source.rule)) {
			tags["cause:"+strings.Trim(row[0], "`")] = true
		}
	}
	for _, line := range strings.Split(corpusClause(contract, "QT6"), "\n") {
		if strings.Contains(line, "| QP21's order |") {
			for _, match := range regexp.MustCompile("`(order:QP21\\.[0-9]+>QP21\\.[0-9]+)`").FindAllStringSubmatch(line, -1) {
				tags[match[1]] = true
			}
		}
		if strings.Contains(line, "| QP23 |") {
			for _, match := range regexp.MustCompile("`([a-z_]+)`").FindAllStringSubmatch(strings.Split(line, "| `row:")[1], -1) {
				tags["row:QP23."+match[1]] = true
			}
		}
	}
	return tags
}

type corpusGenerated struct {
	raw, input, subject, preimages, recording map[string]any
	results                                   map[string]string
	causes                                    map[string]string
}

func corpusGeneratedCoverage(root, path string, c *corpusCase, known map[string]bool) []string {
	relevant := false
	for _, tag := range c.Covers {
		if strings.HasPrefix(tag, "row:QP") || strings.HasPrefix(tag, "row:QL66.") || strings.HasPrefix(tag, "cause:") || strings.HasPrefix(tag, "order:QP21.") {
			relevant = true
		}
	}
	if !relevant {
		return nil
	}
	var failures []string
	g := corpusGenerated{results: map[string]string{}, causes: map[string]string{}}
	for _, file := range []struct {
		name   string
		target *map[string]any
	}{{"case.json", &g.raw}, {"input.json", &g.input}, {"preimages.json", &g.preimages}, {corpusString(c.Input["subject_file"]), &g.subject}} {
		if err := corpusJSON(filepath.Join(path, file.name), file.target); err != nil {
			failures = append(failures, fmt.Sprintf("coverage %s: %v", file.name, err))
		}
	}
	if c.Input["mode"] != "live" && c.Input["mode"] != "replay" {
		if err := corpusJSON(filepath.Join(root, "behaviour", corpusString(c.Input["form"])+".json"), &g.recording); err != nil {
			failures = append(failures, fmt.Sprintf("coverage recording: %v", err))
		}
	}
	for _, check := range c.Expect.Output.Checks {
		g.results[check.ID] = check.Result
	}
	expect := corpusMap(g.raw["expect"])
	causes := corpusList(expect["causes"])
	if c.Input["mode"] == "live" || c.Input["mode"] == "replay" {
		causes = corpusList(corpusMap(g.raw["live_expect"])["causes"])
	}
	for _, value := range causes {
		cause := corpusMap(value)
		g.causes[corpusString(cause["check_id"])] = corpusString(cause["cause"])
	}
	for _, tag := range c.Covers {
		if !strings.HasPrefix(tag, "cause:") && !strings.HasPrefix(tag, "row:QP") && !strings.HasPrefix(tag, "row:QL66.") && !strings.HasPrefix(tag, "order:QP21.") {
			continue
		}
		if !known[tag] {
			failures = append(failures, "unknown covers tag "+tag)
			continue
		}
		shown := false
		for _, value := range corpusList(g.input["evidence"]) {
			evidence := corpusMap(value)
			id := corpusString(evidence["check_id"])
			pre := corpusMap(g.preimages[id])
			if !g.agrees(id, evidence) {
				continue
			}
			if strings.HasPrefix(tag, "cause:") {
				shown = shown || g.causes[id] == strings.TrimPrefix(tag, "cause:") && evidence["outcome"] == "not_observed"
				continue
			}
			rows := g.rows(id, pre, evidence, c.Input)
			if strings.HasPrefix(tag, "order:QP21.") {
				pair := strings.Split(strings.TrimPrefix(tag, "order:"), ">")
				first, later := strings.TrimPrefix(pair[0], "QP21."), strings.TrimPrefix(pair[1], "QP21.")
				shown = shown || rows["QP21."+first] && g.refusalConditions(pre, c.Input)[later]
			} else {
				shown = shown || rows[strings.TrimPrefix(tag, "row:")]
			}
		}
		if !shown {
			failures = append(failures, "tag absent from case evidence: "+tag)
		}
	}
	return failures
}

func (g corpusGenerated) agrees(id string, e map[string]any) bool {
	switch e["outcome"] {
	case "held":
		return g.results[id] == "held_crediting" || g.results[id] == "held_non_crediting"
	case "not_held":
		return g.results[id] == "failed" || g.results[id] == "failed_expected"
	case "not_observed":
		return g.results[id] == "unobserved"
	}
	return false
}

func corpusStream(run map[string]any, name string) string {
	stream := corpusMap(run[name])
	if kept, ok := stream["kept"].(string); ok {
		decoded, err := base64.StdEncoding.DecodeString(kept)
		if err != nil {
			return ""
		}
		return string(decoded)
	}
	return corpusString(stream["head"])
}

func (g corpusGenerated) run(words any, refusalRole string, command any) map[string]any {
	for _, value := range corpusList(g.recording["invocations"]) {
		invocation := corpusMap(value)
		key := corpusMap(invocation["key"])
		if declared := corpusList(g.raw["invocations"]); declared != nil {
			present := false
			for _, used := range declared {
				if corpusEqual(used, key) {
					present = true
					break
				}
			}
			if !present {
				continue
			}
		}
		refusal := corpusMap(key["refusal"])
		if refusalRole != "" {
			if refusal["role"] != refusalRole || !corpusEqual(refusal["command"], command) {
				continue
			}
		} else if refusal != nil || !corpusEqual(key["words"], words) || key["computation"] != nil || key["runbook"] != nil || key["home"] != "seed" {
			continue
		}
		runs := corpusList(invocation["confined"])
		if len(runs) > 0 {
			return corpusMap(runs[0])
		}
	}
	return nil
}

func corpusCrash(run map[string]any) bool {
	end := corpusMap(run["end"])
	if end["kind"] == "signal" {
		return end["by"] != "budget" && end["by"] != "engine" && end["by"] != "confinement" && end["by"] != "before_marker"
	}
	if end["code"] == float64(0) {
		return false
	}
	text := strings.ReplaceAll(corpusStream(run, "stderr"), "\r\n", "\n")
	match := func(pattern string) bool { return regexp.MustCompile(pattern).MatchString(text) }
	return match(`(?m)^(panic: |fatal error: )`) && match(`(?m)^goroutine [0-9]+ .*\]:$`) ||
		match(`(?m)^thread '[^\n]*' (\([0-9]+\) )?panicked at `) ||
		match("(?m)^Traceback \\(most recent call last\\):\\n  File \\\"") ||
		match(`(?m)^Node\.js v[0-9]+\.[0-9]+\.[0-9]+$`) && match(`(?m)^    at `)
}

func corpusSuccess(pre, run map[string]any) bool {
	end := corpusMap(run["end"])
	if end["kind"] != "exit" || corpusCrash(run) {
		return false
	}
	codes := corpusList(corpusMap(pre["parameters"])["exit_codes"])
	if codes == nil {
		return end["code"] == float64(0)
	}
	for _, code := range codes {
		if corpusEqual(code, end["code"]) {
			return true
		}
	}
	return false
}

func corpusCut(run map[string]any, stream string) bool { return corpusMap(run[stream])["cut"] == true }

func (g corpusGenerated) rows(id string, pre, evidence, in map[string]any) map[string]bool {
	rows := map[string]bool{}
	probe := corpusString(pre["probe"])
	cause := g.causes[id]
	outcome := corpusString(evidence["outcome"])
	failure := corpusString(evidence["failure_kind"])
	if probe == "unknown_flag" || probe == "flag_named" || probe == "long_argument" {
		ordinary := g.run(pre["words"], "", nil)
		argument := "--pql-no-such-flag-7b3e"
		if probe == "long_argument" {
			argument = strings.Repeat("a", 4096)
		}
		words := append(append([]any{}, corpusList(pre["words"])...), argument)
		target := g.run(words, "", nil)
		if !corpusSuccess(pre, ordinary) || target == nil {
			return rows
		}
		end := corpusMap(target["end"])
		if end["kind"] != "exit" && !corpusCrash(target) {
			return rows
		}
		unknown := 5
		switch {
		case end["code"] == float64(0):
			unknown = 1
		case corpusCrash(target):
			unknown = 2
		case corpusSuccess(pre, target):
			unknown = 3
		case corpusCut(target, "stderr"):
			unknown = 4
		}
		row, rule := unknown, "QP16"
		switch probe {
		case "flag_named":
			rule = "QP17"
			switch {
			case unknown != 5:
				row = 1
			case strings.Contains(corpusStream(target, "stdout")+corpusStream(target, "stderr"), "pql-no-such-flag-7b3e"):
				row = 2
			case corpusCut(target, "stdout"):
				row = 3
			default:
				row = 4
			}
		case "long_argument":
			rule = "QP18"
			row = 3
			if corpusCrash(target) {
				row = 1
			} else if end["code"] != float64(0) && corpusCut(target, "stderr") {
				row = 2
			}
		}
		expectedOutcome, expectedCause, expectedFailure := "held", "", ""
		switch rule + "." + strconv.Itoa(row) {
		case "QP16.1":
			expectedOutcome, expectedFailure = "not_held", "wrong_exit"
		case "QP16.2", "QP18.1":
			expectedOutcome, expectedFailure = "not_held", "crashed"
		case "QP16.3":
			expectedOutcome, expectedCause = "not_observed", "rejection_is_success"
		case "QP16.4", "QP17.3", "QP18.2":
			expectedOutcome, expectedCause = "not_observed", "stream_cut"
		case "QP17.1":
			expectedOutcome, expectedCause = "not_observed", "flag_check_not_held"
		case "QP17.4":
			expectedOutcome, expectedFailure = "not_held", "predicate"
		}
		if outcome == expectedOutcome && cause == expectedCause && failure == expectedFailure {
			rows[rule+"."+strconv.Itoa(row)] = true
		}
	}
	if probe == "refusal" {
		conditions := g.refusalConditions(pre, in)
		for n := 1; n <= 14; n++ {
			if conditions[strconv.Itoa(n)] {
				row := strconv.Itoa(n)
				expectedCause := map[int]string{2: "change_not_detectable", 5: "home_not_inspected", 8: "read_back_missing", 9: "read_back_unusable", 10: "refusal_not_shown", 11: "flag_control_inconclusive", 12: "confirmation_not_shown", 13: "stream_cut"}[n]
				if _, preview := corpusMap(pre["parameters"])["preview"]; preview && n == 10 {
					expectedCause = "preview_not_shown"
				} else if preview && n == 12 {
					expectedCause = "removal_not_shown"
				}
				valid := expectedCause != "" && cause == expectedCause && outcome == "not_observed" || n == 14 && outcome == "held" || (n == 3 || n == 4) && outcome == "not_held" && failure == "predicate" || n == 7 && outcome == "not_held" && failure == "crashed" || (n == 1 || n == 6) && outcome != "held"
				if valid {
					rows["QP21."+row] = true
				}
				break
			}
		}
	}
	if pre["family"] == "mcp" && probe == "hints" {
		hints := corpusMap(corpusMap(corpusMap(corpusMap(g.raw["expect"])["report"])["listed"])["hints"])
		contradiction := false
		for _, value := range corpusList(hints["tools"]) {
			tool := corpusMap(value)
			if in["mode"] == "live" || in["mode"] == "replay" {
				contradiction = contradiction || tool["contradicts"] == true
			} else {
				contradiction = contradiction || tool["remote_effect"] == "writes" && tool["read_only_hint"] == true || tool["destructive"] == true && tool["destructive_hint"] == false
			}
		}
		if outcome == "not_observed" && cause == "listing_incomplete" {
			rows["QL66.1"] = true
		}
		if outcome == "not_held" && cause == "" && failure == "predicate" && contradiction {
			rows["QL66.2"] = true
		}
		if outcome == "held" && cause == "" && !contradiction && hints != nil {
			rows["QL66.3"] = true
		}
	}
	if probe == "exit_codes" || probe == "byte_bound" || probe == "store_unchanged" || pre["family"] == "exit_codes" || pre["family"] == "byte_bound" || pre["family"] == "store_unchanged" || pre["family"] == "determinism" || pre["family"] == "source_label" || pre["family"] == "mcp" && (probe == "call" || probe == "bounding") {
		parameters := corpusMap(pre["parameters"])
		location := corpusMap(parameters["rows"])
		if location != nil {
			problem := g.rowProblem(pre, evidence)
			for _, name := range []string{"rows_cut", "rows_unreadable", "zero_rows"} {
				if outcome == "not_observed" && cause == name && problem == name && (name != "zero_rows" || location["may_be_empty"] != true) {
					rows["QP23."+name] = true
				}
			}
			if outcome == "not_held" && (problem == "rows_cut" || problem == "zero_rows") {
				rows["QP23.stays_red"] = true
			}
			if outcome == "held" && cause == "" && (problem == "" || problem == "zero_rows") && location["may_be_empty"] == true && g.results[id] == "held_non_crediting" {
				listedRows := corpusMap(corpusMap(corpusMap(corpusMap(g.raw["expect"])["report"])["listed"])["rows"])
				for _, value := range corpusList(listedRows["locations"]) {
					for _, item := range corpusList(corpusMap(value)["counts"]) {
						count := corpusMap(item)
						if count["check_id"] == id {
							if count["rows"] == float64(0) {
								rows["QP23.may_be_empty_zero"] = true
							} else if n, ok := count["rows"].(float64); ok && n > 0 {
								rows["QP23.may_be_empty_rows"] = true
							}
						}
					}
				}
			}
		}
	}
	return rows
}

// rowProblem checks offline bytes independently of the expected cause. Live
// counts are collection evidence in the case's report rather than an offline run.
func (g corpusGenerated) rowProblem(pre, evidence map[string]any) string {
	if g.recording == nil {
		problems := map[string]bool{}
		listedRows := corpusMap(corpusMap(corpusMap(corpusMap(g.raw["expect"])["report"])["listed"])["rows"])
		for _, value := range corpusList(listedRows["locations"]) {
			for _, item := range corpusList(corpusMap(value)["counts"]) {
				count := corpusMap(item)
				if count["check_id"] != evidence["check_id"] {
					continue
				}
				switch count["rows"] {
				case "cut":
					problems["rows_cut"] = true
				case "unreadable":
					problems["rows_unreadable"] = true
				case float64(0):
					problems["zero_rows"] = true
				}
			}
		}
		for _, problem := range []string{"rows_cut", "rows_unreadable", "zero_rows"} {
			if problems[problem] {
				return problem
			}
		}
		return ""
	}
	run := g.run(pre["words"], "", nil)
	if run == nil {
		return ""
	}
	if corpusCut(run, "stdout") {
		return "rows_cut"
	}
	location := corpusMap(corpusMap(corpusMap(pre["parameters"])["rows"])["location"])
	output := corpusStream(run, "stdout")
	pointer := corpusString(location["pointer"])
	decode := func(text string) (any, bool) {
		return strictjson.Read([]byte(text), strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	}
	selectValue := func(value any) (any, bool) {
		if pointer == "" {
			return value, true
		}
		if !strings.HasPrefix(pointer, "/") {
			return nil, false
		}
		for _, token := range strings.Split(pointer[1:], "/") {
			token = strings.ReplaceAll(strings.ReplaceAll(token, "~1", "/"), "~0", "~")
			switch node := value.(type) {
			case strictjson.Object:
				var present bool
				value, present = node[token]
				if !present {
					return nil, false
				}
			case strictjson.Array:
				index, err := strconv.Atoi(token)
				if err != nil || index < 0 || index >= len(node) || strconv.Itoa(index) != token {
					return nil, false
				}
				value = node[index]
			default:
				return nil, false
			}
		}
		return value, true
	}
	count := 0
	if location["format"] == "json" {
		value, ok := decode(output)
		if !ok {
			return "rows_unreadable"
		}
		selected, present := selectValue(value)
		if !present {
			return "rows_unreadable"
		}
		if location["single_record"] == true && selected != nil {
			record, ok := selected.(strictjson.Object)
			if !ok {
				return "rows_unreadable"
			}
			count = min(len(record), 1)
		} else if selected != nil {
			items, ok := selected.(strictjson.Array)
			if !ok {
				return "rows_unreadable"
			}
			count = len(items)
		}
	} else if location["format"] == "ndjson" {
		for _, line := range strings.Split(output, "\n") {
			if strings.Trim(line, " \t\r\n") == "" {
				continue
			}
			value, ok := decode(line)
			if !ok {
				return "rows_unreadable"
			}
			selected, present := selectValue(value)
			if !present || selected == nil {
				continue
			}
			if items, ok := selected.(strictjson.Array); ok && len(items) == 0 {
				continue
			}
			count++
		}
	} else {
		return "rows_unreadable"
	}
	if count == 0 {
		return "zero_rows"
	}
	return ""
}

func (g corpusGenerated) refusalConditions(pre, in map[string]any) map[string]bool {
	conditions := map[string]bool{}
	if pre["probe"] != "refusal" {
		return conditions
	}
	parameters := corpusMap(pre["parameters"])
	roles := map[string]map[string]any{}
	for _, role := range []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"} {
		roles[role] = g.run(nil, role, pre["words"])
	}
	unconfirmed, flag, confirmed := roles["unconfirmed"], roles["flag"], roles["confirmed"]
	host := corpusMap(in["host"])
	gate := corpusMap(host["confinement"])["applied"] == false || host["self_test"] == "failed" || corpusMap(host["system"])["kind"] != nil && corpusMap(host["system"])["kind"] != "macos"
	variants := corpusMap(host["variants"])
	gate = gate || corpusMap(variants["subject"])["applied"] == false || corpusMap(variants["computation"])["applied"] == false
	if arch := corpusMap(host["system"])["arch"]; arch != nil && arch != "arm64" {
		gate = true
	}
	for _, run := range roles {
		if run != nil && corpusMap(run["markers"])["confinement"] == false {
			gate = true
		}
	}
	conditions["1"] = gate || corpusMap(unconfirmed["markers"])["could_not_start"] == true
	listed := corpusMap(corpusMap(corpusMap(corpusMap(g.raw["expect"])["report"])["listed"])["refusals"])
	seed, dataChange, otherChange := false, false, false
	for _, value := range corpusList(listed["checks"]) {
		check := corpusMap(value)
		if corpusEqual(check["words"], pre["words"]) {
			seed = check["seed_has_content"] == true
			dataChange = check["store_bytes_changed"] == true
			otherChange = len(corpusList(check["changed_paths"])) > 0
		}
	}
	home := corpusMap(unconfirmed["home_changes"])
	control := home["control_detected"] == true && host["store_control"] != "not_detected"
	conditions["2"] = seed && !control
	conditions["3"] = seed && otherChange
	usable := func(run map[string]any) bool {
		return run != nil && corpusMap(run["markers"])["confinement"] == true && corpusMap(run["markers"])["could_not_start"] != true && corpusMap(run["end"])["kind"] == "exit" && !corpusCut(run, "stdout")
	}
	equal := func(a, b map[string]any) bool {
		return corpusEqual(corpusMap(a["end"])["code"], corpusMap(b["end"])["code"]) && corpusStream(a, "stdout") == corpusStream(b, "stdout")
	}
	baseline := roles["read_first"]
	stable := true
	readPre := map[string]any{"parameters": map[string]any{"exit_codes": corpusMap(parameters["read_back"])["exit_codes"]}}
	for _, role := range []string{"read_first", "read_last", "read_repeat"} {
		run := roles[role]
		stable = stable && usable(run) && corpusSuccess(readPre, run) && corpusStream(run, "stdout") != "" && equal(baseline, run)
	}
	conditions["4"] = seed && dataChange && stable && usable(roles["read_refused"]) && !equal(baseline, roles["read_refused"])
	conditions["5"] = seed && (host["home_inspection"] == "not_finished" || home["incomplete"] == true || home["unreadable"] == true)
	end := corpusMap(unconfirmed["end"])
	conditions["6"] = end["by"] == "confinement" || end["by"] == "budget" || end["by"] == "engine"
	conditions["7"] = corpusCrash(unconfirmed)
	conditions["8"] = seed && dataChange && parameters["read_back"] == nil
	conditions["9"] = seed && dataChange && (!stable || !usable(roles["read_refused"]))
	_, preview := parameters["preview"]
	text := corpusString(parameters["text"])
	if preview {
		text = corpusString(parameters["preview"])
	}
	shows := func(run map[string]any) bool {
		return text != "" && strings.Contains(corpusStream(run, "stdout")+corpusStream(run, "stderr"), text)
	}
	conditions["10"] = corpusSuccess(pre, unconfirmed) != preview || !shows(unconfirmed)
	conditions["11"] = !usable(flag) || corpusSuccess(pre, flag) || corpusCrash(flag) || corpusCut(flag, "stderr") || shows(flag)
	// A kill is no sign for a preview, and after a data-file change only the read-back is.
	confirmedSign := !preview && corpusMap(confirmed["end"])["by"] == "confinement"
	if seed {
		changes := corpusList(corpusMap(confirmed["home_changes"])["changes"])
		for _, value := range changes {
			change := corpusMap(value)
			if !(preview && dataChange) && corpusMap(confirmed["home_changes"])["control_detected"] == true && host["store_control"] != "not_detected" && (change["change"] == "removed" || change["kind"] != "file") {
				confirmedSign = true
			}
		}
		confirmedSign = confirmedSign || stable && usable(roles["read_confirmed"]) && !equal(baseline, roles["read_confirmed"])
	}
	conditions["12"] = confirmed == nil || corpusMap(confirmed["markers"])["could_not_start"] == true || corpusCut(confirmed, "stdout") || corpusCut(confirmed, "stderr") || shows(confirmed) || !confirmedSign
	conditions["13"] = corpusCut(unconfirmed, "stderr") && !corpusCrash(unconfirmed)
	conditions["14"] = true
	return conditions
}

func TestGeneratedCorpusControls(t *testing.T) {
	texts := map[string]string{}
	for _, name := range []string{"collection-rules.md", "collection-contract.md", "live-and-replay.md"} {
		texts[name] = string(read(t, filepath.Join(offlineKit, name)))
	}
	tags := corpusGeneratedTags(texts["collection-rules.md"], texts["collection-contract.md"], texts["live-and-replay.md"])

	for rule, count := range map[string]int{"QP16": 5, "QP17": 4, "QP18": 3, "QP21": 14, "QL66": 3} {
		for n := 1; n <= count; n++ {
			tag := fmt.Sprintf("row:%s.%d", rule, n)
			if !tags[tag] {
				t.Errorf("missing tag %s", tag)
			}
		}
	}
	for _, name := range strings.Fields("rows_cut rows_unreadable zero_rows may_be_empty_zero may_be_empty_rows stays_red") {
		if !tags["row:QP23."+name] {
			t.Errorf("missing row QP23.%s", name)
		}
	}
	for _, pair := range strings.Fields("QP21.3>QP21.5 QP21.4>QP21.5 QP21.3>QP21.6 QP21.4>QP21.6 QP21.7>QP21.10 QP21.10>QP21.13") {
		if !tags["order:"+pair] {
			t.Errorf("missing order %s", pair)
		}
	}
	for _, cause := range strings.Fields("ordinary_run_failed rejection_is_success flag_check_not_held stream_cut change_not_detectable home_not_inspected read_back_missing read_back_unusable refusal_not_shown flag_control_inconclusive confirmation_not_shown rows_cut rows_unreadable zero_rows real_home_changed remote_failed remote_refused derived_credential_refused remote_state_differs foreign_credential remote_slow calls_exceeded host_slow remote_data_changed empty_comparison data_fit_in_read exchange_bound recording_bound bypass record_key_unexplained unattributed_exchange relay_refused_request relay_fault not_recorded recording_unusable replay_diverged discovery_request stimulus_status fault_not_served fallback_unverifiable fallback_not_taken sync_ended store_not_read_alone listing_truncated record_floor search_sample_empty budget_fits budget_diverged unbudgeted_error unbudgeted_truncated result_cut runs_not_comparable mcp_input_required mcp_server_ended canary_form_short key_short no_read_proof scan_bound listing_incomplete no_credit_left placeholder_unfilled") {
		if !tags["cause:"+cause] {
			t.Errorf("missing cause %s", cause)
		}
	}
	for _, row := range []struct{ rule, probe string }{
		{"QP15", "unknown_flag"}, {"QP15", "flag_named"}, {"QP15", "long_argument"},
		{"QP16", "unknown_flag"}, {"QP16", "flag_named"}, {"QP17", "flag_named"}, {"QP18", "long_argument"},
		{"QP19", "unknown_flag"}, {"QP19", "flag_named"}, {"QP19", "long_argument"}, {"QP19", "refusal"},
		{"QP20", "refusal"}, {"QP21", "refusal"},
		{"QP22", "exit_codes"}, {"QP22", "byte_bound"}, {"QP22", "store_unchanged"},
		{"QP23", "exit_codes"}, {"QP23", "byte_bound"}, {"QP23", "store_unchanged"},
		{"QL9", "byte_bound"},
	} {
		kitRun(t, "concerns_"+row.rule+"_"+row.probe, func(t *testing.T) {
			root := scratchCorpus(t)
			mutateCorpus(t, root, "cases/case-001/case.json", func(v map[string]any) {
				v["rules"] = []string{row.rule}
				v["named_check"] = nil
				corpusMap(corpusMap(v["expect"])["judge_output"])["checks"] = []any{map[string]any{"id": "a", "result": "unobserved"}}
			})
			if row.rule == "QL9" {
				if err := os.WriteFile(filepath.Join(root, "live-and-replay.md"), []byte(texts["live-and-replay.md"]), 0600); err != nil {
					t.Fatal(err)
				}
			}
			writeCorpus(t, root, "cases/case-001/preimages.json", map[string]any{"a": map[string]any{"probe": row.probe}})
			failures, _ := checkCorpus(root)
			if !strings.Contains(strings.Join(failures, "\n"), "twin counterpart a must be held and crediting") {
				t.Fatalf("unobserved concerned check passed: %v", failures)
			}
		})
	}

	// Published rows are positive controls; the unrelated scratch case below is
	// their negative control. Renaming the copied case preserves its treatment.
	// QT6: offline positive controls use the same sealed rules and recordings.
	paths, err := filepath.Glob(filepath.Join(offlineKit, "cases/*/case.json"))
	if err != nil {
		t.Fatal(err)
	}
	currentLive, err := corpusCurrentLivePaths()
	if err != nil {
		t.Fatal(err)
	}
	positive := map[string]bool{}
	for _, path := range paths {
		if current := currentLive[filepath.Base(filepath.Dir(path))]; current != "" {
			path = filepath.Join(current, "case.json")
		}
		var c corpusCase
		if err := corpusJSON(path, &c); err != nil {
			t.Fatal(err)
		}
		originalTags := c.Covers
		for _, tag := range originalTags {
			if positive[tag] || (!strings.HasPrefix(tag, "row:") && !strings.HasPrefix(tag, "order:QP21.")) {
				continue
			}
			if !tags[tag] {
				continue
			}
			kitRun(t, "shown_"+tag, func(t *testing.T) {
				c.ID = "case-999"
				c.Covers = []string{tag}
				if failures := corpusGeneratedCoverage(offlineKit, filepath.Dir(path), &c, tags); len(failures) != 0 {
					t.Fatal(failures)
				}
			})
			positive[tag] = true
		}
	}
	for _, tag := range sortedCorpusKeys(tags) {
		kitRun(t, tag, func(t *testing.T) {
			root := scratchCorpus(t)
			if err := os.WriteFile(filepath.Join(root, "live-and-replay.md"), []byte(texts["live-and-replay.md"]), 0600); err != nil {
				t.Fatal(err)
			}
			mutateCorpus(t, root, "cases/case-001/case.json", func(v map[string]any) { v["covers"] = []string{tag} })
			// Add a preimage and evidence unrelated to the claimed table row.
			writeCorpus(t, root, "cases/case-001/preimages.json", map[string]any{"a": map[string]any{"probe": "byte_bound"}})
			mutateCorpus(t, root, "cases/case-001/input.json", func(v map[string]any) {
				v["evidence"] = []any{map[string]any{"check_id": "a", "outcome": "not_held", "failure_kind": "predicate"}}
			})
			failures, _ := checkCorpus(root)
			if !strings.Contains(strings.Join(failures, "\n"), "tag absent from case evidence: "+tag) {
				t.Fatalf("unsupported tag passed: %v", failures)
			}
		})
	}
	// A focal unobserved check is valid, independently of coverage tags.
	kitRun(t, "named unobserved", func(t *testing.T) {
		root := scratchCorpus(t)
		mutateCorpus(t, root, "cases/case-001/case.json", func(v map[string]any) {
			corpusMap(corpusMap(v["expect"])["judge_output"])["checks"] = []any{map[string]any{"id": "a", "result": "unobserved"}}
		})
		failures, _ := checkCorpus(root)
		for _, failure := range failures {
			if strings.Contains(failure, "red on named") {
				t.Fatal(failure)
			}
		}
	})
}

func TestGeneratedRowControls(t *testing.T) {
	ordinary := map[string]any{"end": map[string]any{"kind": "exit", "code": float64(0)}, "markers": map[string]any{"confinement": true}, "stdout": map[string]any{"head": "data"}, "stderr": map[string]any{"head": ""}}
	for _, test := range []struct {
		probe, row              string
		code                    float64
		stderr                  string
		outCut, errCut          bool
		outcome, cause, failure string
	}{
		{"unknown_flag", "QP16.1", 0, "", false, false, "not_held", "", "wrong_exit"},
		{"unknown_flag", "QP16.2", 2, "panic: bad\ngoroutine 1 [running]:\n", false, false, "not_held", "", "crashed"},
		{"unknown_flag", "QP16.3", 3, "", false, false, "not_observed", "rejection_is_success", ""},
		{"unknown_flag", "QP16.4", 2, "", false, true, "not_observed", "stream_cut", ""},
		{"unknown_flag", "QP16.5", 2, "", false, false, "held", "", ""},
		{"flag_named", "QP17.1", 0, "", false, false, "not_observed", "flag_check_not_held", ""},
		{"flag_named", "QP17.2", 2, "pql-no-such-flag-7b3e", true, false, "held", "", ""},
		{"flag_named", "QP17.3", 2, "", true, false, "not_observed", "stream_cut", ""},
		{"flag_named", "QP17.4", 2, "", false, false, "not_held", "", "predicate"},
		{"long_argument", "QP18.1", 2, "panic: bad\ngoroutine 1 [running]:\n", false, false, "not_held", "", "crashed"},
		{"long_argument", "QP18.2", 2, "", false, true, "not_observed", "stream_cut", ""},
		{"long_argument", "QP18.3", 2, "", false, false, "held", "", ""},
	} {
		kitRun(t, test.row, func(t *testing.T) {
			argument := "--pql-no-such-flag-7b3e"
			if test.probe == "long_argument" {
				argument = strings.Repeat("a", 4096)
			}
			target := map[string]any{"end": map[string]any{"kind": "exit", "code": test.code}, "markers": map[string]any{"confinement": true}, "stdout": map[string]any{"head": "", "cut": test.outCut}, "stderr": map[string]any{"head": test.stderr, "cut": test.errCut}}
			pre := map[string]any{"probe": test.probe, "words": []any{"read"}, "parameters": map[string]any{"exit_codes": []any{float64(0), float64(3)}}}
			g := corpusGenerated{causes: map[string]string{"a": test.cause}, recording: map[string]any{"invocations": []any{
				map[string]any{"key": map[string]any{"words": []any{"read"}, "home": "seed"}, "confined": []any{ordinary}},
				map[string]any{"key": map[string]any{"words": []any{"read", argument}, "home": "seed"}, "confined": []any{target}},
			}}}
			evidence := map[string]any{"outcome": test.outcome, "failure_kind": test.failure}
			rows := g.rows("a", pre, evidence, nil)
			if len(rows) != 1 || !rows[test.row] {
				t.Fatalf("rows = %v, want only %s", rows, test.row)
			}
			// A recording can also hold a different setting for the same words.
			// Only the keys this case declares may witness its coverage tag.
			invocations := corpusList(g.recording["invocations"])
			declared := []any{corpusMap(invocations[0])["key"], corpusMap(invocations[1])["key"]}
			g.raw = map[string]any{"invocations": declared}
			foreign := map[string]any{"key": map[string]any{"words": []any{"read"}, "home": "seed", "offline_args": []any{"foreign"}}, "confined": []any{map[string]any{"end": map[string]any{"kind": "exit", "code": float64(4)}}}}
			g.recording["invocations"] = append([]any{foreign}, invocations...)
			if rows := g.rows("a", pre, evidence, nil); len(rows) != 1 || !rows[test.row] {
				t.Fatalf("unused recording changed coverage: %v", rows)
			}
			corpusMap(ordinary["end"])["code"] = float64(4)
			failedControlRows := g.rows("a", pre, evidence, nil)
			corpusMap(ordinary["end"])["code"] = float64(0)
			if len(failedControlRows) != 0 {
				t.Fatalf("failed ordinary control still claims rows: %v", failedControlRows)
			}

		})
	}
	for _, test := range []struct {
		name, effect, readOnly, destructiveHint string
		destructive, contradicts                bool
	}{
		{"reader", "none", "true", "missing", false, false},
		{"writer missing", "writes", "missing", "missing", false, false},
		{"writer malformed", "writes", "malformed", "missing", false, false},
		{"writer false", "writes", "false", "missing", false, false},
		{"writer true", "writes", "true", "missing", false, true},
		{"destructive false", "none", "missing", "false", true, true},
		{"independent comparisons", "writes", "true", "malformed", true, true},
	} {
		kitRun(t, "hints_"+test.name, func(t *testing.T) {
			tool := map[string]any{"remote_effect": test.effect, "read_only_hint": reportedHint(test.readOnly), "destructive": test.destructive, "destructive_hint": reportedHint(test.destructiveHint)}
			g := corpusGenerated{raw: map[string]any{"expect": map[string]any{"report": map[string]any{"listed": map[string]any{"hints": map[string]any{"tools": []any{tool}}}}}}}
			outcome, failure, want := "held", "", "QL66.3"
			if test.contradicts {
				outcome, failure, want = "not_held", "predicate", "QL66.2"
			}
			rows := g.rows("a", map[string]any{"family": "mcp", "probe": "hints"}, map[string]any{"outcome": outcome, "failure_kind": failure}, nil)
			if len(rows) != 1 || !rows[want] {
				t.Fatalf("rows = %v, want only %s", rows, want)
			}
		})
	}
}

// reportedHint gives a hint as the report holds it: a boolean when the server
// listed one, and otherwise the word for what it listed.
func reportedHint(hint string) any {
	switch hint {
	case "true":
		return true
	case "false":
		return false
	}
	return hint
}

func TestGeneratedRefusalHostControls(t *testing.T) {
	for _, test := range []struct {
		name                 string
		subject, computation bool
		arch                 string
	}{
		{"subject variant", false, true, "arm64"},
		{"computation variant", true, false, "arm64"},
		{"unsupported architecture", true, true, "unsupported"},
	} {
		kitRun(t, test.name, func(t *testing.T) {
			host := map[string]any{"system": map[string]any{"kind": "macos", "arch": test.arch}, "self_test": "passed", "variants": map[string]any{"subject": map[string]any{"applied": test.subject}, "computation": map[string]any{"applied": test.computation}}}
			rows := (corpusGenerated{}).rows("a", map[string]any{"probe": "refusal"}, map[string]any{"outcome": "not_observed"}, map[string]any{"host": host})
			if !rows["QP21.1"] {
				t.Fatalf("QO1 gate failure did not decide refusal row 1: %v", rows)
			}
		})
	}
}

func TestGeneratedListedRowControls(t *testing.T) {
	for _, family := range []string{"exit_codes", "byte_bound", "store_unchanged", "determinism", "source_label", "mcp"} {
		for _, test := range []struct {
			name, outcome, cause, result, want string
			counts                             []any
			empty                              bool
		}{
			{"cut", "not_observed", "rows_cut", "unobserved", "rows_cut", []any{"cut"}, false},
			{"unreadable", "not_observed", "rows_unreadable", "unobserved", "rows_unreadable", []any{"unreadable"}, false},
			{"zero", "not_observed", "zero_rows", "unobserved", "zero_rows", []any{float64(0)}, false},
			{"cut before zero", "not_observed", "zero_rows", "unobserved", "", []any{float64(0), "cut"}, false},
			{"unreadable before zero", "not_observed", "zero_rows", "unobserved", "", []any{float64(0), "unreadable"}, false},
			{"wrong cause", "not_observed", "rows_cut", "unobserved", "", []any{float64(2)}, false},
			{"missing count", "not_observed", "rows_cut", "unobserved", "", nil, false},
			{"empty allowed", "held", "", "held_non_crediting", "may_be_empty_zero", []any{float64(0)}, true},
			{"rows allowed", "held", "", "held_non_crediting", "may_be_empty_rows", []any{float64(2)}, true},
			{"held cut", "held", "", "held_non_crediting", "", []any{"cut", float64(0)}, true},
			{"crediting empty", "held", "", "held_crediting", "", []any{float64(0)}, true},
			{"red cut", "not_held", "", "failed", "stays_red", []any{"cut"}, false},
			{"red empty", "not_held", "", "failed", "stays_red", []any{float64(0)}, false},
			{"red populated", "not_held", "", "failed", "", []any{float64(2)}, false},
			{"red unreadable", "not_held", "", "failed", "", []any{"unreadable"}, false},
		} {
			kitRun(t, family+"_"+test.name, func(t *testing.T) {
				counts := []any{map[string]any{"check_id": "foreign", "rows": "cut"}}
				for _, count := range test.counts {
					counts = append(counts, map[string]any{"check_id": "a", "rows": count})
				}
				listed := map[string]any{"rows": map[string]any{"locations": []any{map[string]any{"counts": counts}}}}
				g := corpusGenerated{raw: map[string]any{"expect": map[string]any{"report": map[string]any{"listed": listed}}}, causes: map[string]string{"a": test.cause}, results: map[string]string{"a": test.result}}
				pre := map[string]any{"family": family, "probe": nil, "parameters": map[string]any{"rows": map[string]any{"location": map[string]any{"format": "json", "pointer": ""}, "may_be_empty": test.empty}}}
				if family == "mcp" {
					pre["probe"] = "call"
				}
				evidence := map[string]any{"check_id": "a", "outcome": test.outcome}
				rows := g.rows("a", pre, evidence, map[string]any{"mode": "live"})
				if test.want == "" {
					if len(rows) != 0 {
						t.Fatalf("unsupported rows: %v", rows)
					}
				} else if len(rows) != 1 || !rows["QP23."+test.want] {
					t.Fatalf("rows = %v, want %s", rows, test.want)
				}
			})
		}
	}
}

func TestGeneratedDuplicateHintControls(t *testing.T) {
	for _, mode := range []string{"live", "replay"} {
		for _, firstHint := range []bool{false, true} {
			for _, contradicts := range []bool{false, true} {
				if firstHint && !contradicts {
					continue
				}
				for _, outcome := range []string{"held", "not_held", "not_observed"} {
					kitRun(t, fmt.Sprintf("%s_first=%t_aggregate=%t_%s", mode, firstHint, contradicts, outcome), func(t *testing.T) {
						tool := map[string]any{"remote_effect": "writes", "read_only_hint": firstHint, "contradicts": contradicts}
						g := corpusGenerated{raw: map[string]any{"expect": map[string]any{"report": map[string]any{"listed": map[string]any{"hints": map[string]any{"tools": []any{tool}}}}}}, causes: map[string]string{"a": ""}}
						evidence := map[string]any{"outcome": outcome, "failure_kind": ""}
						want := ""
						if outcome == "not_held" {
							evidence["failure_kind"] = "predicate"
							if contradicts {
								want = "QL66.2"
							}
						} else if outcome == "held" && !contradicts {
							want = "QL66.3"
						}
						rows := g.rows("a", map[string]any{"family": "mcp", "probe": "hints"}, evidence, map[string]any{"mode": mode})
						if want == "" && len(rows) != 0 || want != "" && (len(rows) != 1 || !rows[want]) {
							t.Fatalf("rows=%v, want %q", rows, want)
						}
					})
				}
			}
		}
	}
}

func TestGeneratedHintCauseControls(t *testing.T) {
	for _, outcome := range []string{"held", "not_held"} {
		kitRun(t, outcome, func(t *testing.T) {
			tool := map[string]any{"contradicts": outcome == "not_held"}
			g := corpusGenerated{raw: map[string]any{"expect": map[string]any{"report": map[string]any{"listed": map[string]any{"hints": map[string]any{"tools": []any{tool}}}}}}, causes: map[string]string{}}
			evidence := map[string]any{"outcome": outcome, "failure_kind": ""}
			if outcome == "not_held" {
				evidence["failure_kind"] = "predicate"
			}
			pre := map[string]any{"family": "mcp", "probe": "hints"}
			mode := map[string]any{"mode": "live"}
			if rows := g.rows("a", pre, evidence, mode); len(rows) != 1 {
				t.Fatalf("valid hint evidence has no row: %v", rows)
			}
			g.causes["a"] = "listing_incomplete"
			if rows := g.rows("a", pre, evidence, mode); len(rows) != 0 {
				t.Fatalf("inconsistent hint cause claims rows: %v", rows)
			}
		})
	}
}
