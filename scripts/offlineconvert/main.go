//go:build scripted

// offlineconvert converts sealed real-route cases without executing a subject
// or the engine. Run from the repository root with go run -tags scripted
// ./scripts/offlineconvert --out docs/specs/conformance/cases case-001 ... .
package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
)

func main() {
	out := flag.String("out", "docs/specs/conformance/cases", "destination case parent (cases must not exist)")
	check := flag.Bool("check", false, "compare existing cases with fresh conversions without writing")
	flag.Parse()
	if flag.NArg() == 0 {
		fmt.Fprintln(os.Stderr, "supply at least one case id")
		os.Exit(1)
	}
	for _, id := range flag.Args() {
		files, err := conversion(".", id)
		if err == nil {
			if *check {
				err = compare(filepath.Join(*out, id), files)
			} else {
				err = publish(filepath.Join(*out, id), files)
			}
		}
		if err != nil {
			fmt.Fprintf(os.Stderr, "%s: %v\n", id, err)
			os.Exit(1)
		}
	}
}

func encode(v any) ([]byte, error) {
	b, err := json.MarshalIndent(v, "", "  ")
	return append(b, '\n'), err
}

// conversion retains sealed ancillary inputs except the explicitly upgraded
// foreign-baseline envelope. Changed expectations come from caseassembly's
// independent oracle, with real tiers assigned under QE9.
func conversion(root, id string) (map[string][]byte, error) {
	if !regexp.MustCompile(`^case-([0-9]{3}|[1-9][0-9]{3})$`).MatchString(id) {
		return nil, fmt.Errorf("invalid case id")
	}
	var listing struct {
		Cases []struct {
			ID, Route string
			Input     struct {
				CaseSHA    string `json:"case_sha256"`
				SubjectSHA string `json:"subject_sha256"`
			}
		}
	}
	if err := caseassembly.Read(filepath.Join(root, "testdata/offline-case-match.json"), &listing); err != nil {
		return nil, err
	}
	route, caseSHA, subjectSHA := "", "", ""
	for _, row := range listing.Cases {
		if row.ID == id {
			route, caseSHA, subjectSHA = row.Route, row.Input.CaseSHA, row.Input.SubjectSHA
		}
	}
	if route != "real" {
		return nil, fmt.Errorf("route %q is not real", route)
	}
	source := filepath.Join(root, "docs/specs/conformance-collection-1.5/cases", id)
	files := map[string][]byte{}
	entries, err := os.ReadDir(source)
	if err != nil {
		return nil, err
	}
	for _, entry := range entries {
		if !entry.Type().IsRegular() {
			return nil, fmt.Errorf("unsupported case member %s", entry.Name())
		}
		b, err := os.ReadFile(filepath.Join(source, entry.Name()))
		if err != nil {
			return nil, err
		}
		files[entry.Name()] = b
	}
	var c caseassembly.Case
	if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
		return nil, err
	}
	for name, want := range map[string]string{"case.json": caseSHA, c.Input.SubjectFile: subjectSHA} {
		if fmt.Sprintf("%x", sha256.Sum256(files[name])) != want {
			return nil, fmt.Errorf("%s differs from route inventory", name)
		}
	}
	if c.ID != id || c.Input.Mode != "offline" {
		return nil, fmt.Errorf("case identity or mode differs")
	}
	if c.Kind == "judge-checked" {
		var sealedInput map[string]any
		if err := caseassembly.Read(filepath.Join(source, "input.json"), &sealedInput); err != nil {
			return nil, err
		}
		if err := realTierCompatible(sealedInput, c.Expect); err != nil {
			return nil, err
		}
	}
	completed, input, err := caseassembly.OfflineOracle(root, source, c)
	if err != nil {
		return nil, fmt.Errorf("expectation: %w", err)
	}
	subjectBytes, err := caseassembly.CompleteOfflineSubject(c, files[c.Input.SubjectFile])
	if err != nil {
		return nil, fmt.Errorf("subject: %w", err)
	}
	var subject, preimages, behaviour, baseline map[string]any
	if err := decode(subjectBytes, &subject); err != nil {
		return nil, fmt.Errorf("subject: %w", err)
	}
	if subject["subject_file_version"] != "1.5" {
		return nil, fmt.Errorf("subject_file_version cannot be converted without changing the tested input")
	}
	if completed.Kind == "judge-checked" {
		if err := caseassembly.Read(filepath.Join(source, "preimages.json"), &preimages); err != nil {
			return nil, fmt.Errorf("preimages: %w", err)
		}
	}
	if c.Input.Baseline != nil {
		if err := caseassembly.Read(filepath.Join(source, *c.Input.Baseline), &baseline); err != nil {
			return nil, err
		}
	}
	if completed.Kind == "judge-checked" {
		if err := caseassembly.Read(filepath.Join(root, "docs/specs/conformance-collection-1.5/behaviour", c.Input.Form+".json"), &behaviour); err != nil {
			return nil, err
		}
	}
	calls, err := caseassembly.OfflineStartedCalls(completed, subject, input, preimages, behaviour, baseline)
	if err != nil {
		return nil, fmt.Errorf("expect.calls: %w", err)
	}
	expect := map[string]any{}
	members := []string{"exit_code", "rule", "report"}
	if completed.Kind == "judge-checked" {
		members = []string{"exit_code", "judge_output", "report"}
		format, ok := completed.Expect["offline_format"].(map[string]any)
		if !ok {
			return nil, fmt.Errorf("expect.offline_format unavailable")
		}
		for _, name := range []string{"statements", "left_out", "unstated", "unstated_calls"} {
			value, ok := format[name]
			if !ok {
				return nil, fmt.Errorf("expect.%s unavailable", name)
			}
			expect[name] = value
		}
		expect["calls"] = calls
		if causes, ok := completed.Expect["causes"]; ok {
			expect["causes"] = causes
		}
	}
	for _, name := range members {
		value, ok := completed.Expect[name]
		if !ok {
			return nil, fmt.Errorf("expect.%s unavailable", name)
		}
		expect[name] = value
	}
	if err := neutralRuleDigests(expect); err != nil {
		return nil, err
	}
	var document map[string]any
	if err := decode(files["case.json"], &document); err != nil {
		return nil, err
	}
	document["kind"], document["expect"], document["invocations"] = completed.Kind, expect, calls
	if err := currentRules(root, id, document, expect); err != nil {
		return nil, err
	}
	sourceInput := document["input"].(map[string]any)
	delete(sourceInput, "host")
	delete(sourceInput, "verifier")
	files[c.Input.SubjectFile] = append(bytes.TrimRight(subjectBytes, "\n"), '\n')
	// QE19 excludes descriptive expected/observed values from comparison, but
	// the complete judge-input schema still requires them and the evaluator.
	if completed.Kind == "judge-checked" {
		if input == nil {
			return nil, fmt.Errorf("input.json unavailable")
		}
		var sealedInput map[string]any
		if err := caseassembly.Read(filepath.Join(source, "input.json"), &sealedInput); err != nil {
			return nil, err
		}
		old := map[any]map[string]any{}
		for _, value := range sealedInput["evidence"].([]any) {
			row := value.(map[string]any)
			old[row["check_id"]] = row
		}
		for _, value := range input["evidence"].([]any) {
			row := value.(map[string]any)
			for _, name := range []string{"expected", "observed", "evaluator"} {
				v, ok := old[row["check_id"]][name]
				if !ok {
					return nil, fmt.Errorf("input.json/evidence/%v/%s unavailable", row["check_id"], name)
				}
				row[name] = v
			}
		}
		if err := completeTiers(input, expect, subject, preimages); err != nil {
			return nil, err
		}
		files["input.json"], err = encode(input)
		if err != nil {
			return nil, err
		}
	} else {
		delete(files, "input.json")
		delete(files, "preimages.json")
	}
	// Baseline 1.0/1.1 envelopes predate the current schema. A QR22 case
	// retains its confined-baseline meaning in a 1.5 envelope: entries,
	// preimages and standings are unchanged, and it remains foreign.
	if c.Input.Baseline != nil && completed.Expect["rule"] == "QR22" &&
		(baseline["baseline_version"] == "1.0" || baseline["baseline_version"] == "1.1") {
		baseline["baseline_version"], baseline["spec_version"] = "1.5", "1.5"
		baseline["lane"], baseline["live_preimages"] = "offline", map[string]any{}
		files[*c.Input.Baseline], err = encode(baseline)
		if err != nil {
			return nil, err
		}
	}
	files["case.json"], err = encode(document)
	return files, err
}

// neutralRuleDigests writes the zeros that live cases hold. QE19: the runner
// computes the three digests, so an edit to a rule must not change a case.
func neutralRuleDigests(expect map[string]any) error {
	report, _ := expect["report"].(map[string]any)
	rules, _ := report["rules"].(map[string]any)
	for _, name := range []string{"judge", "conformance", "steering"} {
		entry, ok := rules[name].(map[string]any)
		if !ok {
			return fmt.Errorf("expect.report.rules.%s unavailable", name)
		}
		entry["digest"] = strings.Repeat("0", 64)
	}
	return nil
}

func decode(b []byte, v any) error {
	d := json.NewDecoder(bytes.NewReader(b))
	d.UseNumber()
	return d.Decode(v)
}

// Mkdir reserves a case exclusively, including against an empty pre-existing
// folder. A failed write leaves the reserved folder for inspection, never reuse.
func publish(destination string, files map[string][]byte) error {
	if err := os.MkdirAll(filepath.Dir(destination), 0755); err != nil {
		return err
	}
	if err := os.Mkdir(destination, 0755); err != nil {
		return fmt.Errorf("will not overwrite case: %w", err)
	}
	for _, name := range slices.Sorted(func(yield func(string) bool) {
		for name := range files {
			if !yield(name) {
				return
			}
		}
	}) {
		f, err := os.OpenFile(filepath.Join(destination, name), os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0644)
		if err != nil {
			return err
		}
		_, writeErr := f.Write(files[name])
		closeErr := f.Close()
		if writeErr != nil {
			return writeErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func compare(destination string, files map[string][]byte) error {
	entries, err := os.ReadDir(destination)
	if err != nil {
		return err
	}
	if len(entries) != len(files) {
		return fmt.Errorf("converted file set differs")
	}
	for _, entry := range entries {
		expected, ok := files[entry.Name()]
		if !ok {
			return fmt.Errorf("unexpected member %s", entry.Name())
		}
		actual, err := os.ReadFile(filepath.Join(destination, entry.Name()))
		if err != nil {
			return err
		}
		if !bytes.Equal(actual, expected) {
			return fmt.Errorf("%s differs from fresh conversion", entry.Name())
		}
	}
	return nil
}

// QE9 assigns real tiers from the declarations, independent of any grade.
func completeTiers(input, expect, subject, preimages map[string]any) error {
	input["claimed_tier"] = "live"
	tiers := map[any]string{}
	for _, value := range input["evidence"].([]any) {
		row := value.(map[string]any)
		pre, ok := preimages[row["check_id"].(string)].(map[string]any)
		if !ok {
			return fmt.Errorf("input.json/evidence/%v/tier: preimage unavailable", row["check_id"])
		}
		invocations := []string{}
		if pre["probe"] == "planted_secret" {
			if params, ok := pre["parameters"].(map[string]any); ok {
				if commands, ok := params["commands"].([]any); ok {
					for _, c := range commands {
						invocations = append(invocations, invocationTier(subject, c.(map[string]any)["words"]))
					}
				}
			}
		} else if pre["probe"] != "discovery" && pre["probe"] != "refusal" {
			invocations = append(invocations, invocationTier(subject, pre["words"]))
		}
		overall := "live"
		if len(invocations) > 0 && !slices.Contains(invocations, "live") {
			overall = "offline"
		}
		row["tier"] = overall
		position := 0
		for _, value := range row["targets"].([]any) {
			target := value.(map[string]any)
			tier := overall
			if target["kind"] == "invocation" {
				tier = "live"
				if position < len(invocations) {
					tier = invocations[position]
				}
				position++
			}
			target["tier"] = tier
		}
		tiers[row["check_id"]] = overall
	}
	output := expect["judge_output"].(map[string]any)
	if anchor, ok := output["anchor"].(map[string]any); ok {
		if baseline, ok := anchor["baseline"].(map[string]any); ok {
			for _, value := range baseline["entries"].([]any) {
				entry := value.(map[string]any)
				tier, ok := tiers[entry["check_id"]]
				if !ok {
					return fmt.Errorf("expect.judge_output.anchor.baseline/%v/tier unavailable", entry["check_id"])
				}
				entry["tier"] = tier
			}
		}
	}
	return nil
}

func invocationTier(subject map[string]any, value any) string {
	words, ok := value.([]any)
	if !ok {
		return "live"
	}
	var prefix []any
	longest := -1
	for _, value := range subject["commands"].([]any) {
		command := value.(map[string]any)
		p := command["words"].([]any)
		if len(p) > longest && len(p) <= len(words) && slices.Equal(p, words[:len(p)]) {
			prefix = p
			longest = len(p)
		}
	}
	if longest < 0 {
		return "live"
	}
	for _, value := range subject["offline"].([]any) {
		setting := value.(map[string]any)
		for _, value := range setting["applies_to"].([]any) {
			if slices.Equal(prefix, value.([]any)) {
				return "offline"
			}
		}
	}
	return "live"
}

// QT6: retain only defined citations and include a rejection's deciding rule.
func currentRules(root, id string, document, expect map[string]any) error {
	defined := map[string]bool{}
	ruleFiles, err := filepath.Glob(filepath.Join(root, "docs/specs/conformance/*.md"))
	if err != nil {
		return err
	}
	definition := regexp.MustCompile(`\*\*(Q[A-Z][0-9]+)\.`)
	for _, path := range ruleFiles {
		data, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		for _, match := range definition.FindAllSubmatch(data, -1) {
			defined[string(match[1])] = true
		}
	}
	rules := []any{}
	for _, rule := range document["rules"].([]any) {
		if defined[rule.(string)] {
			rules = append(rules, rule)
		}
	}
	if rule, ok := expect["rule"].(string); ok && !slices.Contains(rules, any(rule)) {
		if !defined[rule] {
			return fmt.Errorf("%s: undefined expect.rule %s", id, rule)
		}
		rules = append(rules, rule)
	}
	if len(rules) == 0 {
		return fmt.Errorf("%s: no current rule", id)
	}
	document["rules"] = rules
	ruleTag := regexp.MustCompile(`Q[A-Z]+[0-9]+`)
	for _, tag := range document["covers"].([]any) {
		for _, rule := range ruleTag.FindAllString(tag.(string), -1) {
			if !defined[rule] {
				return fmt.Errorf("%s: covers tag %s names undefined rule %s", id, tag, rule)
			}
		}
	}

	return nil
}

// Claimed tier governs N1, trial selection, and prompt/comparison tiers.
// Replacing it cannot preserve a sealed expectation that depends on it.
func realTierCompatible(input, expect map[string]any) error {
	output, _ := expect["judge_output"].(map[string]any)
	anchor, _ := output["anchor"].(map[string]any)
	dependent := anchor["reason"] == "test_run" || anchor["rule"] == "N1"
	if input["claimed_tier"] == "scripted" {
		dependent = dependent || input["request"] == "anchor"
		if trials, ok := input["trials"].([]any); ok {
			dependent = dependent || len(trials) > 0
		}
		if required, ok := input["required"].([]any); ok {
			for _, value := range required {
				row, _ := value.(map[string]any)
				dependent = dependent || row["kind"] == "prompt" || row["kind"] == "comparison"
			}
		}
	}
	if dependent {
		return fmt.Errorf("sealed input or output depends on claimed tier scripted; a real run claims live (judge N1/section 4a); cannot preserve expectation")
	}
	return nil
}
