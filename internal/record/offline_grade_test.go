package record_test

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/scorecard"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type actionSource struct{ changed bool }

func (actionSource) Controls() (observe.Controls, error) {
	return observe.Controls{ConfinementApplied: true, SelfTestPassed: true, SubjectVariant: observe.VariantResult{Applied: true}, ComputationVariant: observe.VariantResult{Applied: true}, PrivateCopyUnchanged: true, KnownFastWithin: true}, nil
}
func (actionSource) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	return observe.Run{}, fmt.Errorf("unexpected observation")
}
func (s actionSource) OfflineHomeChanges() ([]string, grade.OfflineHomeFacts, error) {
	if s.changed {
		return []string{"z/config", "data/store"}, grade.OfflineHomeFacts{}, nil
	}
	return nil, grade.OfflineHomeFacts{}, nil
}

// QO8, QD3, QH34, QE24: the grade boundary carries the collector's typed
// statements and the guard's relative path into the actual stored record and
// the terminal scorecard. No subject is launched by this boundary test.
func TestOfflineGradeCauseBoundary(t *testing.T) {
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint(changed), func(t *testing.T) {
			dir := t.TempDir()
			if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "bin", "subject"), []byte("synthetic"), 0600); err != nil {
				t.Fatal(err)
			}
			file := filepath.Join(dir, "subject.json")
			const input = `{"subject_file_version":"1.0","binary":"bin/subject","facts":{"read_only":false,"has_destructive_ops":false,"store_backed":false,"has_cli":true,"bounding":"declared"},"commands":[{"words":[],"class":"safe","writes":false,"exit_codes":[0],"byte_bound":4096,"budget_seconds":10}],"declared_count":0,"seed":null,"store":null,"offline":[],"bookkeeping":[],"secret":null,"runbooks":[],"markers":[],"prompts":{"version":"none"}}`
			if err := os.WriteFile(file, []byte(input), 0600); err != nil {
				t.Fatal(err)
			}
			var saved store.Record
			var checks []collect.Check
			deps := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil },
				IDs:           func() (int, int) { return 1000, 1000 },
				ReadStoreRoot: func() (string, error) { return filepath.Join(dir, "absent"), nil },
				StoreRoot:     func() (string, error) { return filepath.Join(dir, "durable"), nil },
				Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(dir, "workspaces")) },
				Source: func(grade.Planned, *throwaway.Workspace) (observe.Source, func() error, error) {
					return actionSource{changed: changed}, func() error { return nil }, nil
				},
				Write: func(r store.Record) error { saved = r; return nil },
				Collect: func(p plan.Plan, _ observe.Source) ([]collect.Check, error) {
					for _, ch := range p.Checks {
						result := decide.Result{Outcome: decide.NotObserved, Reason: "input_missing"}
						var discovery *decide.Discovery
						if ch.Remote.Unstated {
							result.Cause = "remote_effect_unstated"
						}
						if ch.Preimage["probe"] == "discovery" {
							result.Cause = "remote_effect_unstated"
							discovery = &decide.Discovery{Ran: true}
						}
						checks = append(checks, collect.Check{Plan: ch, Result: result, Discovery: discovery})
					}
					return checks, nil
				},
			}
			var out bytes.Buffer
			code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, deps, &out)
			if err != nil || code == 70 {
				t.Fatalf("%d %v %s", code, err, out.String())
			}
			if len(saved.NextActions) == 0 {
				t.Fatal("no stored actions")
			}
			wantCount := 0
			for _, ch := range checks {
				want := "remote_effect_unstated"
				if changed {
					want = "real_home_changed"
				} else if ch.Result.Cause != want {
					continue
				}
				wantCount++
				count := 0
				for _, value := range saved.NextActions {
					a := requireFixtureType[plan.Object](t, value)
					if a["check_id"] != ch.Plan.ID {
						continue
					}
					count++
					if a["cause"] != want {
						t.Fatal(a)
					}
					action := requireFixtureType[string](t, a["action"])
					if strings.Count(out.String(), "  next action: "+grade.Escape(action)) < 1 {
						t.Fatalf("missing action: %s", out.String())
					}
					if changed {
						if !strings.HasPrefix(action, "Path relative to home: data/store.") || strings.Contains(action, dir) {
							t.Fatal(action)
						}
					} else if !strings.Contains(action, "Command []:") || !strings.Contains(action, "version 1.5") {
						t.Fatal(action)
					}
				}
				if count != 1 {
					t.Fatalf("%s has %d actions", ch.Plan.ID, count)
				}
			}
			cause := "remote_effect_unstated"
			if changed {
				cause = "real_home_changed"
			}
			if strings.Count(out.String(), "  cause: "+cause) != wantCount {
				t.Fatal(out.String())
			}
			if wantCount == 0 {
				t.Fatal("boundary did not exercise a cause")
			}
			if changed && strings.Count(out.String(), "Path relative to home: data/store.") != wantCount {
				t.Fatal(out.String())
			}
		})
	}
}

// QE16, QE24: actions use the same terminal escape path as other subject text.
func TestOfflineActionTerminalEscaping(t *testing.T) {
	s := plan.Object{"subject_file_version": "1.5", "commands": plan.Array{plan.Object{"words": plan.Array{"look\u202e"}}}}
	output := plan.Object{"checks": plan.Array{plan.Object{"id": "a", "result": "unobserved", "reason": "input_missing"}}, "dimensions": plan.Array{plan.Object{"dimension": "execution", "state": "INCOMPLETE", "reason": nil}}, "verdict": plan.Object{"plain": "incomplete", "sub_label": nil}, "counts": plan.Object{}, "comparison": plan.Object{}}
	ctx := record.ActionContext{OfflineChecks: map[string]record.OfflineCheck{"a": {Result: decide.Result{Cause: "remote_effect_unstated"}, Statements: []subject.CallStatement{{Statement: subject.Unstated, Command: plan.Array{"look\u202e"}}}}}}
	actions, _, _ := record.Interim(s, output, nil, ctx)
	doc := plan.Object{"mode": "offline", "judge_output": output, "judge_input": plan.Object{"required": plan.Array{plan.Object{"id": "a", "dimension": "execution"}}}, "next_actions": actions}
	var out bytes.Buffer
	if err := scorecard.Render(&out, doc, nil, grade.Escape, nil); err != nil {
		t.Fatal(err)
	}
	got := out.String()
	if !strings.Contains(got, `Command ["look\u{202e}"]`) || strings.ContainsRune(got, '\u202e') {
		t.Fatal(got)
	}
}
