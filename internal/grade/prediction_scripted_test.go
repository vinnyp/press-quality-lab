//go:build scripted

package grade

import (
	"bytes"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type predictedEnding struct {
	Phase string   `json:"phase"`
	Rules []string `json:"rules"`
}

func allowedRule(e predictedEnding, rule string) bool {
	for _, r := range e.Rules {
		base, _, _ := strings.Cut(r, ".")
		if base == rule {
			return true
		}
	}
	return false
}
func TestPredictedCheckEndings(t *testing.T) {
	// QD5, QO2, QO4, QE19, QT5: compare pending case evidence and served keys.
	// QO1, QT6: independent predictions check every resolution, including pending checks.
	const kit = "../../" + kitpath.Offline
	var predictions struct {
		Cases []struct {
			Case   string          `json:"case"`
			Kind   string          `json:"kind"`
			Ending predictedEnding `json:"ending"`
			Checks []struct {
				Level  int             `json:"deciding_level"`
				ID     string          `json:"id"`
				Ending predictedEnding `json:"ending"`
			} `json:"checks"`
		} `json:"cases"`
	}
	if err := caseassembly.Read("../../scripts/ratchet/pr17-prediction.json", &predictions); err != nil {
		t.Fatal(err)
	}
	counts := map[string]int{}
	for _, prediction := range predictions.Cases {
		if prediction.Ending.Phase == "excluded" {
			continue
		}
		t.Run(strings.ReplaceAll(prediction.Case, "-", "_"), func(t *testing.T) {
			source := filepath.Join(kit, "cases", prediction.Case)
			var c caseassembly.Case
			if err := caseassembly.Read(filepath.Join(source, "case.json"), &c); err != nil {
				t.Fatal(err)
			}
			layout := caseassembly.Assemble(t, kit, source, c)
			if c.Input.Baseline != nil && c.Input.Request != "anchor" {
				completed, _, err := caseassembly.OfflineOracle(kitpath.Resolve(".", "."), source, c)
				if err != nil {
					t.Fatal(err)
				}
				if completed.Expect["rule"] == "QR22" {
					options := Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Baseline: layout.Baseline, Scripted: true}
					deps := Dependencies{OfflineApproval: func(Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return filepath.Join(layout.Config, "absent"), nil }, IDs: func() (int, int) { return 1000, 1000 }, Source: func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
						t.Fatal("collection after foreign baseline refusal")
						return nil, nil, nil
					}}
					code, err := Run(options, deps, &bytes.Buffer{})
					assertFailure(t, code, err, 2, "QR22", "baseline_confined")
					counts["foreign_baseline"]++
					return
				}
			}
			data, err := os.ReadFile(filepath.Join(layout.Subject, c.Input.SubjectFile))
			if err != nil {
				t.Fatal(err)
			}
			// U9 moves all subject-file derivation refusals ahead of planning.
			// Judge-checked endings follow the PR9 prediction.
			expectedRule := stringValue(c.Expect["rule"])
			if prediction.Kind == "derivation-only" && (strings.HasPrefix(expectedRule, "QS") || expectedRule == "QP7" || expectedRule == "QP10" || expectedRule == "QA4" || expectedRule == "QA9") {
				options := Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Scripted: true}
				var output bytes.Buffer
				code, err := Run(options, Dependencies{OfflineApproval: func(Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil }, IDs: func() (int, int) { return 1000, 1000 }}, &output)
				var refusal *Error
				if code != 2 || !errors.As(err, &refusal) || refusal.Rule != expectedRule || output.Len() != 0 {
					t.Fatalf("U9: code=%d error=%v output=%q; want exit 2 %s", code, err, output.String(), expectedRule)
				}
				counts["derivation"]++
				return
			}
			s, refusal := subject.Parse(data)
			if refusal != nil {
				if prediction.Kind != "derivation-only" || prediction.Ending.Phase == "unrefused" || !allowedRule(prediction.Ending, refusal.Rule) {
					t.Fatalf("subject refusal %v; want %+v", refusal, prediction.Ending)
				}
				counts["derivation"]++
				return
			}
			o := Options{SubjectFile: filepath.Join(layout.Subject, c.Input.SubjectFile), Scope: c.Input.Scope, Baseline: layout.Baseline, Anchor: c.Input.Request == "anchor", Scripted: true}
			in, err := planningInput(o, s)
			if err != nil {
				var fault *Error
				if prediction.Ending.Phase != "safe_read" || !errors.As(err, &fault) || fault.Code != 70 || !allowedRule(prediction.Ending, fault.Rule) {
					t.Fatalf("snapshot %v; want %+v", err, prediction.Ending)
				}
				counts["safe_read"]++
				return
			}
			if prediction.Ending.Phase == "safe_read" {
				t.Fatal("predicted safe-read refusal reached planning")
			}
			p, err := plan.Build(in.Input)
			if err != nil {
				t.Fatal(err)
			}
			if prediction.Ending.Phase == "planning" {
				t.Fatal("predicted planning gap reached collection")
			}
			host, err := json.Marshal(c.Input.Host)
			if err != nil {
				t.Fatal(err)
			}
			recording, err := os.ReadFile(filepath.Join(kit, "behaviour", c.Input.Form+".json"))
			if err != nil {
				t.Fatal(err)
			}
			var trace bytes.Buffer
			raw, err := scripted.Read(host, recording, &trace)
			if err != nil {
				t.Fatal(err)
			}
			if prediction.Kind == "derivation-only" {
				// QE6: predicted refusals stop at the pre-check; pending cases follow the real loop.
				var output strings.Builder
				workspaceParent := t.TempDir()
				dependencies := Dependencies{OfflineApproval: func(Planned) error { return nil }, ReadStoreRoot: func() (string, error) { return t.TempDir() + "/absent", nil },
					Workspace: func() (*throwaway.Workspace, error) {
						return throwaway.BeginAt(filepath.Join(workspaceParent, "workspaces"))
					},
					IDs:       func() (int, int) { return 1000, 1000 },
					StoreRoot: func() (string, error) { t.Fatal("derivation reached store"); return "", nil },
					Source: func(Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
						return raw, func() error { return nil }, nil
					},
				}
				code, err := Run(o, dependencies, &output)
				var refusal *Error
				wantCode := 2
				if prediction.Ending.Phase == "unrefused" {
					wantCode = 70
				}
				if code != wantCode || !errors.As(err, &refusal) || !allowedRule(prediction.Ending, refusal.Rule) {
					t.Fatalf("derivation code=%d err=%v; want %+v", code, err, prediction.Ending)
				}
				counts["derivation"]++
				return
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
			var pres map[string]any
			if err := caseassembly.Read(filepath.Join(source, "preimages.json"), &pres); err != nil {
				t.Fatal(err)
			}
			predByID := map[string]struct {
				Level  int
				Ending predictedEnding
			}{}
			for _, pred := range prediction.Checks {
				predByID[pred.ID] = struct {
					Level  int
					Ending predictedEnding
				}{pred.Level, pred.Ending}
			}
			var subjectJSON map[string]any
			if err := json.Unmarshal(data, &subjectJSON); err != nil {
				t.Fatal(err)
			}
			var inputJSON map[string]any
			if err := caseassembly.Read(filepath.Join(source, "input.json"), &inputJSON); err != nil {
				t.Fatal(err)
			}
			oldEvidence := map[string]map[string]any{}
			for _, value := range traceArray(inputJSON["evidence"]) {
				entry := traceObject(value)
				oldEvidence[entry["check_id"].(string)] = entry
			}
			completedCase, completedInput, completionError := caseassembly.OfflineOracle(kitpath.Resolve(".", "."), source, c)
			if completionError != nil {
				t.Fatal(completionError)
			}
			inputJSON = completedInput
			causes := map[string]string{}
			for _, value := range traceArray(completedCase.Expect["causes"]) {
				row := traceObject(value)
				cause, _ := row["cause"].(string)
				causes[row["check_id"].(string)] = cause
			}

			// Only the explicitly listed evidence changes replace a historical
			// deciding level; all other independent level assertions remain.
			for _, value := range traceArray(inputJSON["evidence"]) {
				entry := traceObject(value)
				id := entry["check_id"].(string)
				same := true
				for _, field := range []string{"outcome", "reason", "failure_kind", "target_size", "precondition_observed", "tier", "targets"} {
					same = same && reflect.DeepEqual(oldEvidence[id][field], entry[field])
				}
				if same {
					continue
				}
				prior, present := predByID[id]
				if !present {
					continue
				}
				prior.Level = offlineExpectedLevel(entry, traceObject(pres[id]), causes[id])
				predByID[id] = prior
				for i := range prediction.Checks {
					if prediction.Checks[i].ID == id {
						prediction.Checks[i].Level = prior.Level
					}
				}
			}
			// QP15 makes the ordinary run first and shares it across these
			// checks; the flag run is also shared. A failed ordinary control
			// does not suppress either later run. QE24 names its cause.
			added := argumentPredictions(t, subjectJSON, c.Input.Host, pres, inputJSON, predByID, recording)
			expectedTrace := independentTrace(t, recording, c.Input.Host, subjectJSON, inputJSON, pres, predByID)
			insert := len(expectedTrace)
			for i, key := range expectedTrace {
				if key["runbook"] != nil {
					insert = i
					break
				}
			}
			extraTrace := argumentTrace(t, subjectJSON, added)
			expectedTrace = append(expectedTrace[:insert], append(extraTrace, expectedTrace[insert:]...)...)
			actualTrace, traceErr := traceList(trace.Bytes())
			if traceErr != nil {
				t.Fatal(traceErr)
			}
			if !traceMatches(actualTrace, expectedTrace) {
				t.Errorf("served order differs: got %d runs want %d", len(actualTrace), len(expectedTrace))
				for i := 0; i < len(actualTrace) && i < len(expectedTrace); i++ {
					if !reflect.DeepEqual(actualTrace[i], expectedTrace[i]) {
						t.Logf("first trace difference %d: got %s want %s", i, mustJSON(t, actualTrace[i]), mustJSON(t, expectedTrace[i]))
						break
					}
				}
			}
			gotIDs, wantIDs := []string{}, []string{}
			for _, check := range checks {
				gotIDs = append(gotIDs, check.Plan.ID)
			}
			for _, check := range prediction.Checks {
				wantIDs = append(wantIDs, check.ID)
			}
			for id := range added {
				wantIDs = append(wantIDs, id)
			}
			slices.Sort(gotIDs)
			slices.Sort(wantIDs)
			if !reflect.DeepEqual(gotIDs, wantIDs) {
				t.Fatalf("check ids got %v want %v", gotIDs, wantIDs)
			}
			for _, check := range checks {
				if want, ok := added[check.Plan.ID]; ok {
					compareArgumentPrediction(t, check, want)
					compareDecided(t, inputJSON, check)
					continue
				}
				for _, want := range prediction.Checks {
					if check.Plan.ID != want.ID {
						continue
					}

					if want.Ending.Phase == "deciding" {
						if check.Result.Level != want.Level {
							t.Errorf("check %s: %+v; want level %d", want.ID, check.Result, want.Level)
						}
						compareDecided(t, inputJSON, check)

					} else {
						t.Errorf("check %s: %+v; want %+v", want.ID, check.Result, want.Ending)
					}
				}
			}
			counts["decide"]++
		})
	}
	if !reflect.DeepEqual(counts, map[string]int{"decide": 112, "derivation": 31, "foreign_baseline": 6}) {
		t.Fatalf("phase counts %v", counts)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}
