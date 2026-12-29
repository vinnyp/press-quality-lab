//go:build scripted

package main

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// QT6: a converter preserves defined rules, adds expect.rule, and rejects
// empty citations and covers tags naming a retired clause for any case id.
func TestCurrentRules(t *testing.T) {
	root := t.TempDir()
	directory := filepath.Join(root, "docs/specs/conformance")
	if err := os.MkdirAll(directory, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, "rules.md"), []byte("- **QS1. One file.**\n- **QR22. Baselines.**\nRetired: QT2.\n"), 0600); err != nil {
		t.Fatal(err)
	}
	for _, row := range []struct {
		name   string
		rules  []any
		expect map[string]any
		covers []any
		want   []any
		fault  string
	}{
		{"nonadjacent", []any{"QS1"}, map[string]any{}, []any{"order:QS5>QA7", "order:QS5>QD4"}, []any{"QS1"}, ""},
		{"filter", []any{"QS1", "QT2"}, map[string]any{}, []any{}, []any{"QS1"}, ""},
		{"add", []any{"QT2"}, map[string]any{"rule": "QR22"}, []any{}, []any{"QR22"}, ""},
		{"once", []any{"QR22"}, map[string]any{"rule": "QR22"}, []any{}, []any{"QR22"}, ""},
		{"empty", []any{"QT2"}, map[string]any{}, []any{}, nil, "case-9999: no current rule"},
		{"covers", []any{"QS1"}, map[string]any{}, []any{"order:QS1.1>QT2.2"}, nil, "case-9999: covers tag order:QS1.1>QT2.2 names undefined rule QT2"},
		{"expect", []any{"QS1"}, map[string]any{"rule": "QT2"}, []any{}, nil, "case-9999: undefined expect.rule QT2"},
	} {
		t.Run(row.name, func(t *testing.T) {
			doc := map[string]any{"rules": row.rules, "covers": row.covers}
			err := currentRules(root, "case-9999", doc, row.expect)
			if row.fault != "" {
				if err == nil || !strings.Contains(err.Error(), row.fault) {
					t.Fatalf("got %v, want %s", err, row.fault)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if len(doc["covers"].([]any)) != 0 {
				t.Fatalf("retired ordering tags remain: %v", doc["covers"])
			}
			if !reflect.DeepEqual(doc["rules"], row.want) {
				t.Fatalf("got %v, want %v", doc["rules"], row.want)
			}
		})
	}
}

// Judge N1 and section 4a: real conversion cannot keep tier-dependent results.
func TestRealTierCompatible(t *testing.T) {
	for _, row := range []struct {
		name          string
		input, output map[string]any
		rejected      bool
	}{
		{"plain", map[string]any{"claimed_tier": "scripted", "request": "grade"}, nil, false},
		{"anchor", map[string]any{"claimed_tier": "scripted", "request": "anchor"}, nil, true},
		{"live_anchor", map[string]any{"claimed_tier": "live", "request": "anchor"}, nil, false},
		{"output_reason", nil, map[string]any{"anchor": map[string]any{"reason": "test_run"}}, true},
		{"output_rule", nil, map[string]any{"anchor": map[string]any{"rule": "N1"}}, true},
		{"trial", map[string]any{"claimed_tier": "scripted", "trials": []any{map[string]any{}}}, nil, true},
		{"prompt", map[string]any{"claimed_tier": "scripted", "required": []any{map[string]any{"kind": "prompt"}}}, nil, true},
		{"comparison", map[string]any{"claimed_tier": "scripted", "required": []any{map[string]any{"kind": "comparison"}}}, nil, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			err := realTierCompatible(row.input, map[string]any{"judge_output": row.output})
			if (err != nil) != row.rejected {
				t.Fatalf("got %v rejected=%v", err, row.rejected)
			}
			if err != nil && !strings.Contains(err.Error(), "claimed tier scripted") {
				t.Fatal(err)
			}
		})
	}
}
