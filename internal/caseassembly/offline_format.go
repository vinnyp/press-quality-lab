//go:build scripted || necessity_test || (darwin && macos_evidence)

package caseassembly

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
)

// OfflineRulesExpectation computes QR19 from disk independently of ruleset and
// plan. Test binaries and the corpus's uncommitted builds have unknown commits.
func OfflineRulesExpectation(root string) (map[string]any, error) {
	rules := map[string]any{"approved": nil, "reason": "unknown_commit", "commit": "unknown"}
	for _, spec := range []struct{ name, version string }{{"judge", "1.1"}, {"conformance", "2.0"}, {"steering", "1.3"}} {
		base := filepath.Join(root, "docs/specs", spec.name)
		names, err := filepath.Glob(filepath.Join(base, "*.md"))
		if err != nil {
			return nil, err
		}
		schemas, err := filepath.Glob(filepath.Join(base, "schema", "*.json"))
		if err != nil {
			return nil, err
		}
		names = append(names, schemas...)
		slices.Sort(names)
		rows := []any{}
		for _, name := range names {
			if filepath.Base(name) == "CHANGES.md" || filepath.Base(name) == "CASES.md" {
				continue
			}
			data, err := os.ReadFile(name)
			if err != nil {
				return nil, err
			}
			relative, err := filepath.Rel(base, name)
			if err != nil {
				return nil, err
			}
			rows = append(rows, []any{filepath.ToSlash(relative), "file", fmt.Sprintf("%x", sha256.Sum256(data))})
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("no rule files in %s", spec.name)
		}
		data, err := json.Marshal(rows)
		if err != nil {
			return nil, err
		}
		rules[spec.name] = map[string]any{"version": spec.version, "digest": fmt.Sprintf("%x", sha256.Sum256(data))}
	}
	return rules, nil
}

// CompleteOfflineFormat supplies universal QE17/QE23/QE27/QE28/QR5 metadata
// from the case's own subject and reviewed judge oracle. It never reads a run.
func CompleteOfflineFormat(c *Case, subject, preimages map[string]any, baselines ...map[string]any) error {
	if c.Input.Mode != "offline" {
		return nil
	}
	rules, err := OfflineRulesExpectation(kitpath.Resolve(".", "."))
	if err != nil {
		return err
	}
	output := copyExpectedOutput(c.Expect["judge_output"])
	// Semantic differences are already reviewed in the central inventory. Use
	// that output only to derive the redundant summary, never as a run oracle.
	listing, err := ReadOfflineDifferences(kitpath.Resolve(".", "."))
	if err != nil {
		return err
	}
	view := map[string]any{"judge_output": output}
	collected := c.Kind == "judge-checked"
	for _, entry := range listing.Cases {
		if entry.ID != c.ID {
			continue
		}
		for _, change := range entry.Differences {
			if change.Member == "/record_present" {
				collected = change.New == true
			}
			if strings.HasPrefix(change.Member, "/judge_output") {
				parts := strings.Split(strings.TrimPrefix(change.Member, "/"), "/")
				for i, part := range parts {
					parts[i] = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
				}
				// Verify the old value before applying a reviewed semantic edit.
				if err := applyOracleMember(view, parts, change); err != nil {
					return fmt.Errorf("offline summary %s %s: %w", c.ID, change.Member, err)
				}
			}
		}
	}
	foreign := false
	if len(baselines) > 0 && baselines[0] != nil {
		baseline := baselines[0]
		lane, _ := baseline["lane"].(string)
		version, _ := baseline["baseline_version"].(string)
		foreign = (lane == "" || lane == "offline") && version != "2.0"
	}
	if foreign && c.Input.Request != "anchor" {
		collected = false
	}
	output = view["judge_output"]
	offline := map[string]any{"statements": []any{}, "compared": []any{}, "foreign_baseline": nil, "left_out": nil, "unstated": []any{}, "unstated_calls": []any{}}
	if subject != nil && (collected || !strings.HasPrefix(fmt.Sprint(c.Expect["rule"]), "QS") && !strings.HasPrefix(fmt.Sprint(c.Expect["rule"]), "QA") && !strings.HasPrefix(fmt.Sprint(c.Expect["rule"]), "QP")) {
		data, err := json.Marshal(subject)
		if err != nil {
			return err
		}
		data, err = CompleteOfflineSubject(*c, data)
		if err != nil {
			return err
		}
		if err := json.Unmarshal(data, &subject); err != nil {
			return err
		}
		for _, value := range oracleArray(subject["commands"]) {
			command := oracleObject(value)
			if _, ok := command["changes_remote"].(bool); !ok {
				offline["unstated"] = append(oracleArray(offline["unstated"]), map[string]any{"command": command["words"], "source": "declared"})
			}
		}
	}
	if collected {
		compared, comparison := offlineCompared(subject)
		offline["compared"] = compared
		if foreign {
			offline["foreign_baseline"] = "baseline_confined"
		}
		help, found, err := oracleHelpWalk(*c)
		if err != nil {
			return err
		}
		for _, words := range found {
			declared := false
			for _, value := range oracleArray(subject["commands"]) {
				if slices.Equal(oracleArray(oracleObject(value)["words"]), oracleArray(words)) {
					declared = true
					break
				}
			}
			if !declared {
				offline["unstated"] = append(oracleArray(offline["unstated"]), map[string]any{"command": words, "source": "help"})
			}
		}
		if c.Input.Host["private_copy"] != "changed" {
			offline["unstated_calls"] = oracleUnstatedCalls(subject, preimages, help)
		}
		statements := []any{
			"This grade ran without confinement. The subject and its computations ran with your privileges, in temporary homes set by environment only.",
			"Network use was not checked, and a result may depend on the network.",
			"Files outside the temporary homes and the compared places were not watched.",
			comparison,
		}
		if len(oracleArray(oracleObject(subject["live"])["config_paths"])) > 0 {
			if _, present := subject["config_paths"]; !present {
				statements = append(statements, "The list live.config_paths was not used. To compare those paths offline, list them in config_paths at the root of the file.")
			}
		}
		statements = append(statements, "Every command was asked for help. A command that ignores the request runs.")
		for _, value := range oracleArray(oracleObject(output)["checks"]) {
			ch := oracleObject(value)
			id, _ := ch["id"].(string)
			if oracleObject(preimages[id])["probe"] == "planted_secret" && (ch["result"] == "held_crediting" || ch["result"] == "held_non_crediting") {
				statements = append(statements, "The planted secret was judged by its file's access time, which the subject or another program can change. Sending the secret over the network was not checked.")
				break
			}
		}
		statements = append(statements, "This record may hold anything the subject printed.")
		offline["statements"] = statements
		left := map[string]any{"count": json.Number("0"), "checks": []any{}, "passed": []any{}, "not_checked": []any{}}
		for _, value := range oracleArray(oracleObject(output)["dimensions"]) {
			d := oracleObject(value)
			switch d["state"] {
			case "GREEN", "XPASS":
				left["passed"] = append(oracleArray(left["passed"]), d["dimension"])
			case "NOT-CHECKED":
				left["not_checked"] = append(oracleArray(left["not_checked"]), d["dimension"])
			}
		}
		offline["left_out"] = left
	}
	c.Expect["offline_collected"] = collected
	c.Expect["offline_format"] = offline
	c.Expect["rules"] = rules
	delete(c.Expect, "standing")
	delete(c.Expect, "baseline_standing")
	if report := oracleObject(c.Expect["report"]); report != nil {
		report = OfflineReportProjection(report)
		if slices.Contains(c.Input.Scope, "steering") {
			rules = nil
		}
		report["report_version"] = "6"
		report["rules"] = copyExpectedOutput(rules)
		if rules == nil {
			report["rules"] = nil
		}
		report["offline"] = copyExpectedOutput(offline)
		delete(report, "standing")
		delete(report, "baseline_standing")
		delete(report, "withdrawn")
		c.Expect["report"] = report
	}
	return nil
}

// OfflineBuildRulesExpectation supplies QR4/QR20 facts for a separately built
// corpus executable. Reading Go's build information does not run the engine.
func OfflineBuildRulesExpectation(root, binary string) (map[string]any, error) {
	rules, err := OfflineRulesExpectation(root)
	if err != nil {
		return nil, err
	}
	info, err := buildinfo.ReadFile(binary)
	if err != nil {
		return nil, err
	}
	revision, modified := "", ""
	for _, setting := range info.Settings {
		switch setting.Key {
		case "vcs.revision":
			revision = setting.Value
		case "vcs.modified":
			modified = setting.Value
		}
	}
	if modified != "false" || len(revision) != 40 || strings.Trim(revision, "0123456789abcdef") != "" {
		return rules, nil
	}
	rules["commit"], rules["reason"] = revision, "no_match"
	var listing struct {
		Approved []map[string]any `json:"approved"`
	}
	if err := Read(filepath.Join(root, "docs/specs/approved.json"), &listing); err != nil {
		return nil, err
	}
	for _, entry := range listing.Approved {
		matches := true
		for _, name := range []string{"judge", "conformance", "steering"} {
			matches = matches && oracleObject(entry[name])["digest"] == oracleObject(rules[name])["digest"]
		}
		if matches {
			rules["approved"], rules["reason"] = entry["name"], nil
		}
	}
	return rules, nil
}

// SubstituteOfflineRules replaces only independently read build facts. An
// early refusal's null rules stay null because it never read the rules list.
func SubstituteOfflineRules(c *Case, rules map[string]any) {
	if c.Input.Mode != "offline" || rules == nil {
		return
	}
	c.Expect = copyExpectedOutput(c.Expect).(map[string]any)
	c.Expect["rules"] = copyExpectedOutput(rules)
	if report := oracleObject(c.Expect["report"]); report != nil && report["rules"] != nil {
		report["rules"] = copyExpectedOutput(rules)
	}
}

// OfflineReportProjection removes from a sealed expectation the two
// confinement observations that QE25 no longer lists. It is never applied to a
// run's report, so a run that still holds one of them fails.
func OfflineReportProjection(report map[string]any) map[string]any {
	if report == nil {
		return nil
	}
	out := copyExpectedOutput(report).(map[string]any)
	for _, value := range oracleArray(oracleObject(oracleObject(out["listed"])["refusals"])["checks"]) {
		row := oracleObject(value)
		delete(row, "confirmed_killed")
		delete(row, "remote_effect_not_seen")
	}
	return out
}

// QH34/QE27: only declared paths are named, in file order. Store sidecars
// and descendants are covered by their declared place, not listed separately.
func offlineCompared(subject map[string]any) ([]any, string) {
	paths := []any{}
	if store, ok := subject["store"].(string); ok {
		paths = append(paths, store)
	}
	paths = append(paths, oracleArray(subject["config_paths"])...)
	if len(paths) == 0 {
		return paths, "Nothing in your real home was compared."
	}
	names := make([]string, len(paths))
	for i, path := range paths {
		names[i] = path.(string)
	}
	return paths, "Compared in your real home: " + strings.Join(names, ", ") + "."
}
