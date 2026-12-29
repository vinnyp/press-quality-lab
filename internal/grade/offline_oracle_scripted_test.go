//go:build scripted

package grade

import (
	"encoding/json"
	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// offlineExpectedLevel follows the surviving stages of collection §2. The
// inventory supplies the changed public result, never the engine's decision.
func offlineExpectedLevel(evidence, preimage map[string]any, cause string) int {
	if cause == "remote_effect_unstated" && preimage["probe"] != "discovery" {
		return 2
	}
	switch evidence["reason"] {
	case "placeholder_unfilled":
		return 2
	case "earlier_step_failed":
		return 4
	case "computation_failed":
		return 6
	}
	switch preimage["probe"] {
	case "unknown_flag", "flag_named", "long_argument":
		return 7
	}
	switch evidence["failure_kind"] {
	case "wrong_exit", "crashed", "over_budget":
		return 7
	}
	return 8
}

// TestCaptureOfflineResolutions exposes collection's cause before record output,
// for reviewing the temporary inventory while the known cause writer is fixed.
func TestCaptureOfflineResolutions(t *testing.T) {
	directory := os.Getenv("PQL_OFFLINE_DIFFERENCES")
	if directory == "" {
		return
	}
	kit := "../../" + kitpath.Offline
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		t.Fatal(err)
	}

	for _, entry := range entries {
		sourceDir := filepath.Join(kit, "cases", entry.Name())
		var metadata caseassembly.Case
		if err := caseassembly.Read(filepath.Join(sourceDir, "case.json"), &metadata); err != nil {
			t.Fatal(err)
		}
		if metadata.Input.Mode != "offline" || metadata.Input.Verifier != "scripted" || metadata.Kind != "judge-checked" && metadata.Expect["rule"] != "QS1" {
			continue
		}
		t.Run(strings.ReplaceAll(entry.Name(), "-", "_"), func(t *testing.T) {
			var c caseassembly.Case
			if err := caseassembly.Read(filepath.Join(sourceDir, "case.json"), &c); err != nil {
				t.Fatal(err)
			}
			layout := caseassembly.Assemble(t, kit, sourceDir, c)
			data, err := os.ReadFile(filepath.Join(layout.Subject, c.Input.SubjectFile))
			if err != nil {
				t.Fatal(err)
			}
			s, refusal := subject.Parse(data)
			if refusal != nil {
				if c.Kind == "derivation-only" {
					t.Logf("subject remains rejected: %v", refusal)
					return
				}
				t.Fatal(refusal)
			}
			in, err := planningInput(Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Baseline: layout.Baseline, Anchor: c.Input.Request == "anchor", Scripted: true}, s)
			if err != nil {
				t.Fatal(err)
			}
			p, err := plan.Build(in.Input)
			if err != nil {
				t.Fatal(err)
			}
			host, err := json.Marshal(c.Input.Host)
			if err != nil {
				t.Fatal(err)
			}
			recording, err := os.ReadFile(filepath.Join(kit, "behaviour", c.Input.Form+".json"))
			if err != nil {
				t.Fatal(err)
			}
			raw, err := scripted.Read(host, recording, nil)
			if err != nil {
				t.Fatal(err)
			}
			if err := raw.Required(plan.Array{}); err != nil {
				t.Fatal(err)
			}
			checks, _, err := gatherSignals(func(p plan.Plan, s observe.Source) ([]collect.Check, error) {
				return collect.Collect(p, s, collect.Options{RunDirectory: t.TempDir()})
			}, p, raw, nil, 0)
			if err != nil {
				t.Fatal(err)
			}
			results := map[string]any{}
			for _, ch := range checks {
				results[ch.Plan.ID] = map[string]any{"level": ch.Result.Level, "outcome": ch.Result.Outcome, "reason": ch.Result.Reason, "failure_kind": ch.Result.FailureKind, "cause": ch.Result.Cause}
			}
			output, err := json.MarshalIndent(results, "", "  ")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(directory, c.ID+".resolutions.json"), output, 0600); err != nil {
				t.Fatal(err)
			}
		})
	}
}
