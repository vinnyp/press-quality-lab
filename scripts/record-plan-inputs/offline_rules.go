package main

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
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
