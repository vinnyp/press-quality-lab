//go:build scripted

package corpusrunner

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

// TestOfflineDifferenceCapture writes review material only on explicit request.
// It runs the same assembly and comparison as the corpus, retaining all results
// so the inventory generator can report every changed member in one run.
func TestOfflineDifferenceCapture(t *testing.T) {
	directory := os.Getenv("PQL_OFFLINE_DIFFERENCES")
	if directory == "" {
		return
	}
	if os.Getenv("PQL_OFFLINE_DIFFERENCES_REUSE") == "1" {
		paths, err := filepath.Glob(filepath.Join(directory, "case-*.json"))
		if err != nil {
			t.Fatal(err)
		}
		for _, path := range paths {
			if strings.HasSuffix(path, ".differences.json") {
				continue
			}
			var capture struct {
				Case          caseassembly.Case `json:"case"`
				ExpectedInput map[string]any    `json:"expected_input"`
				Result        result            `json:"result"`
			}
			if err := caseassembly.Read(path, &capture); err != nil {
				t.Fatal(err)
			}
			writeOfflineDifferenceDocument(t, directory, capture.Case, capture.ExpectedInput, capture.Result)

		}
		return
	}
	binary := filepath.Join(t.TempDir(), "pql")
	suitebuild.Build(t, "cmd/pql", "scripted", binary)
	entries, err := os.ReadDir(filepath.Join(offlineKit, "cases"))
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		var c caseassembly.Case
		source := filepath.Join(offlineKit, "cases", entry.Name())
		if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
			t.Fatal(err)
		}
		if c.Input.Mode != "offline" || c.Input.Verifier != "scripted" {
			continue
		}
		c, want, _, _ := fixtureAt(t, offlineKit, entry.Name())
		t.Run(strings.ReplaceAll(entry.Name(), "-", "_"), func(t *testing.T) {
			l := caseassembly.Assemble(t, offlineKit, source, c)
			r, runErr := runGradeAt(offlineKit, binary, c, l, true)
			problem := ""
			if runErr != nil {
				problem = runErr.Error()
			}
			data, err := json.MarshalIndent(map[string]any{"case": c, "expected_input": want, "result": r, "run_error": problem}, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, c.ID+".json"), data, 0600); err != nil {
				t.Fatal(err)
			}
			writeOfflineDifferenceDocument(t, directory, c, want, r)
		})
	}
}

func writeOfflineDifferenceDocument(t *testing.T, directory string, c caseassembly.Case, input map[string]any, r result) {
	t.Helper()
	var subject, preimages map[string]any
	source := filepath.Join(offlineKit, "cases", c.ID)
	_ = caseassembly.Read(filepath.Join(source, c.Input.SubjectFile), &subject)
	if c.Kind == "judge-checked" {
		if err := caseassembly.Read(filepath.Join(source, "preimages.json"), &preimages); err != nil {
			t.Fatal(err)
		}
	}
	var baseline map[string]any
	if c.Input.Baseline != nil {
		_ = caseassembly.Read(filepath.Join(source, *c.Input.Baseline), &baseline)
	}
	if err := caseassembly.CompleteOfflineExpectation(&c, input, subject, preimages, baseline); err != nil {
		t.Fatal(err)
	}
	caseassembly.SubstituteOfflineRules(&c, r.RuleFacts)
	var report any
	lines := strings.Split(strings.TrimSpace(r.Stderr), "\n")
	decoder := json.NewDecoder(strings.NewReader(lines[len(lines)-1]))
	decoder.UseNumber()
	if err := decoder.Decode(&report); err != nil {
		t.Fatal(err)
	}
	expected, actual := caseassembly.OfflineComparisonDocuments(c, input, caseassembly.OfflineObservation{Served: r.Trace.Served, Exit: r.Exit, Rule: r.Rule, Record: r.Record, Baseline: r.Baseline, Report: report})
	differences := caseassembly.OfflineDocumentDifferences(expected, actual)
	data, err := json.MarshalIndent(differences, "", "  ")
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(directory, c.ID+".differences.json"), data, 0600); err != nil {
		t.Fatal(err)
	}
}
