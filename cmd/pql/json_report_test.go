package main

import (
	"bytes"
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"strings"
	"testing"
)

func TestRejectedJSONReport(t *testing.T) {
	old := collectionDependencies
	t.Cleanup(func() { collectionDependencies = old })
	collectionDependencies = func(o commandOptions) grade.Dependencies {
		d := old(o)
		d.IDs = func() (int, int) { return 1000, 1000 }
		return d
	}
	for _, row := range []struct {
		name   string
		args   []string
		code   int
		report bool
	}{
		{"UnknownFlag", []string{"grade", "--json", "--unknown"}, 64, true},
		{"NamedList", []string{"grade", "--json", "--named-list", "x", "missing"}, 2, true},
		{"MissingValue", []string{"grade", "--json", "--named-list"}, 64, true},
		{"NoJSON", []string{"grade", "--unknown"}, 64, false},
		{"AfterSeparator", []string{"grade", "--", "--json", "extra"}, 64, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			var out, diagnostic bytes.Buffer
			code := run(row.args, strings.NewReader(""), &out, &diagnostic)
			// Root refusal may precede named-list refusal; parsing failures remain 64.
			if code != row.code {
				t.Fatal(code, diagnostic.String())
			}
			lines := strings.Split(strings.TrimSuffix(diagnostic.String(), "\n"), "\n")
			var report map[string]any
			err := json.Unmarshal([]byte(lines[len(lines)-1]), &report)
			if !row.report {
				if err == nil {
					t.Fatal("unexpected report", report)
				}
				return
			}
			if err != nil {
				t.Fatal(err, diagnostic.String())
			}
			reportSchema(t, report)
			withdrawn, ok := report["withdrawn"].([]any)
			if !ok {
				t.Fatal("withdrawn is not an array", report)
			}
			if len(report) != 5 || report["report_version"] != "1" || report["host"] != "not_determined" || report["standing"] != "not_determined" || report["baseline_standing"] != nil || len(withdrawn) != 0 {
				t.Fatal(report)
			}
			if out.Len() != 0 {
				t.Fatal(out.String())
			}
		})
	}
}

// diagnosticsBeforeReport preserves exact assertions on the earlier free text.
func diagnosticsBeforeReport(s string) string {
	lines := strings.SplitAfter(s, "\n")
	if len(lines) < 2 {
		return s
	}
	return strings.Join(lines[:len(lines)-2], "")
}
