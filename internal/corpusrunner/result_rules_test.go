//go:build scripted

package corpusrunner

import (
	"crypto/sha256"
	"debug/buildinfo"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"testing"
)

// resultRules computes QR19 independently from the rule files, and QR4 from
// the tested executable's build information. Case digests are placeholders.
func resultRules(t testing.TB, engine string) map[string]any {
	t.Helper()
	info, err := buildinfo.ReadFile(engine)
	if err != nil {
		t.Fatal(err)
	}
	commit, modified := "unknown", ""
	for _, setting := range info.Settings {
		if setting.Key == "vcs.revision" {
			commit = setting.Value
		}
		if setting.Key == "vcs.modified" {
			modified = setting.Value
		}
	}
	if modified != "false" || !regexp.MustCompile(`^[0-9a-f]{40}$`).MatchString(commit) {
		commit = "unknown"
	}
	result := map[string]any{"approved": nil, "reason": "no_match", "commit": commit}
	if commit == "unknown" {
		result["reason"] = "unknown_commit"
	}
	for _, spec := range []struct{ name, version string }{{"judge", "1.1"}, {"conformance", "2.0"}, {"steering", "1.3"}} {
		base := filepath.Join("../../docs/specs", spec.name)
		names, err := filepath.Glob(filepath.Join(base, "*.md"))
		if err != nil {
			t.Fatal(err)
		}
		schemas, err := filepath.Glob(filepath.Join(base, "schema", "*.json"))
		if err != nil {
			t.Fatal(err)
		}
		names = append(names, schemas...)
		sort.Strings(names)
		rows := []any{}
		for _, path := range names {
			if filepath.Base(path) == "CHANGES.md" || filepath.Base(path) == "CASES.md" {
				continue
			}
			raw, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			relative, err := filepath.Rel(base, path)
			if err != nil {
				t.Fatal(err)
			}
			rows = append(rows, []any{filepath.ToSlash(relative), "file", fmt.Sprintf("%x", sha256.Sum256(raw))})
		}
		raw, err := json.Marshal(rows)
		if err != nil {
			t.Fatal(err)
		}
		result[spec.name] = map[string]any{"version": spec.version, "digest": fmt.Sprintf("%x", sha256.Sum256(raw))}
	}
	var approved struct {
		Approved []map[string]any `json:"approved"`
	}
	raw, err := os.ReadFile("../../docs/specs/approved.json")
	if err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal(raw, &approved); err != nil {
		t.Fatal(err)
	}
	if commit != "unknown" {
		for _, entry := range approved.Approved {
			matches := true
			for _, name := range []string{"judge", "conformance", "steering"} {
				matches = matches && object(entry[name])["digest"] == object(result[name])["digest"]
			}
			if matches {
				result["approved"], result["reason"] = entry["name"], nil
			}
		}
	}
	return result
}

// substituteResultRules replaces only build-dependent identity placeholders.
func substituteResultRules(report, rules map[string]any) {
	if object(report["rules"]) != nil {
		report["rules"] = rules
	}
}

func TestResultRuleSubstitution(t *testing.T) {
	rules := map[string]any{"commit": strings.Repeat("a", 40)}
	for _, present := range []bool{false, true} {
		report := map[string]any{"rules": nil, "host": "not_determined"}
		if present {
			report["rules"] = map[string]any{"commit": "unknown"}
		}
		substituteResultRules(report, rules)
		if present && object(report["rules"])["commit"] != rules["commit"] || !present && report["rules"] != nil || report["host"] != "not_determined" {
			t.Fatal(report)
		}
	}
}
