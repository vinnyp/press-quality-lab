package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
)

func TestOfflineSourceRealHomeChanges(t *testing.T) {
	for _, remote := range []bool{false, true} {
		for _, computation := range []bool{false, true} {
			for _, name := range []string{"store", "store-wal"} {
				t.Run(name+map[bool]string{false: "subject", true: "computation"}[computation]+map[bool]string{false: "local", true: "remote"}[remote], func(t *testing.T) {
					home, account := t.TempDir(), t.TempDir()
					t.Setenv("HOME", home)
					// The only absolute paths given to the synthetic program are test-owned.
					script := "printf changed > '" + filepath.Join(home, name) + "'; printf 17"
					s, key, spec := offlineTestSource(t, script, "")
					s.guardAccountHome = account
					s.resolver.Planned.Subject["store"] = "store"
					if remote {
						s.resolver.Planned.Subject["commands"] = append(homeTestValue[plan.Array](t, s.resolver.Planned.Subject["commands"]), plan.Object{"words": plan.Array{"remote"}, "changes_remote": true})
					}
					s.resolver.Planned.Subject["live"] = plan.Object{"config_paths": plan.Array{"unused"}}
					if computation {
						argv := plan.Array{"/bin/sh", "-c", script}
						spec.CheckID = "compute"
						s.resolver.Planned.Plan.Checks = []plan.Check{{ID: spec.CheckID, Preimage: plan.Object{"expected": plan.Object{"computation": plan.Object{"argv": argv, "files": plan.Object{}}}}}}
						key = observe.Key{"computation": argv}
					}
					if err := os.WriteFile(filepath.Join(home, name), []byte("before"), 0600); err != nil {
						t.Fatal(err)
					}
					offlineTestControls(t, s)
					before, facts, err := s.OfflineHomeChanges()
					if err != nil || len(before) != 0 {
						t.Fatalf("before: %v %v", before, err)
					}
					if !reflect.DeepEqual(facts, grade.OfflineHomeFacts{Compared: []string{"store"}, LiveConfigPathsUnused: true}) {
						t.Fatalf("facts: %+v", facts)
					}
					got := offlineTestRun(t, s, key, spec)
					if string(got.Stdout) != "17" {
						t.Fatalf("program did not finish: %q", got.Stdout)
					}
					paths, _, err := s.OfflineHomeChanges()
					if err != nil || !reflect.DeepEqual(paths, []string{name}) {
						t.Fatalf("changes: %v %v", paths, err)
					}
					for _, path := range paths {
						if strings.Contains(path, home) || strings.Contains(path, account) {
							t.Fatal("home disclosed")
						}
					}
				})
			}
		}
	}
}

func TestOfflineSourceAbsentHomeStillRuns(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	s, key, spec := offlineTestSource(t, "printf ran", "")
	s.guardAccountHome = filepath.Join(t.TempDir(), "absent")
	s.resolver.Planned.Subject["store"] = "store"
	offlineTestControls(t, s)
	run := offlineTestRun(t, s, key, spec)
	if string(run.Stdout) != "ran" {
		t.Fatal("first metadata failure prevented subject run")
	}
	paths, _, err := s.OfflineHomeChanges()
	if err != nil || len(paths) != 0 {
		t.Fatalf("unreadable: %v %v", paths, err)
	}
}

// QS16
// QL6: offline comparison reads root paths and reports an unused live list.
func TestOfflineHomeFactsNoPlacesAndRootOrder(t *testing.T) {
	for _, root := range []bool{false, true} {
		t.Run(map[bool]string{false: "none", true: "with_root_paths"}[root], func(t *testing.T) {
			home := t.TempDir()
			t.Setenv("HOME", home)
			s, _, _ := offlineTestSource(t, "exit 0", "")
			s.guardAccountHome = t.TempDir()
			s.resolver.Planned.Subject["live"] = plan.Object{"config_paths": plan.Array{"unused"}}
			if root {
				s.resolver.Planned.Subject["store"] = "store"
				s.resolver.Planned.Subject["config_paths"] = plan.Array{"z", "a"}
			}
			s.startHomeGuard()
			paths, facts, err := s.OfflineHomeChanges()
			if err != nil || len(paths) != 0 {
				t.Fatalf("changes: %v %v", paths, err)
			}
			if root {
				if !reflect.DeepEqual(facts.Compared, []string{"store", "z", "a"}) || facts.LiveConfigPathsUnused || facts.NothingCompared {
					t.Fatalf("root facts %+v", facts)
				}
			} else if len(facts.Compared) != 0 || !facts.NothingCompared || !facts.LiveConfigPathsUnused {
				t.Fatalf("no-place facts %+v", facts)
			}
			if _, err := os.Stat(filepath.Join(home, "unused")); !os.IsNotExist(err) {
				t.Fatal("unexpected config fixture")
			}
		})
	}
}

func TestOfflineHomeGuardGrade(t *testing.T) {
	home, account := t.TempDir(), t.TempDir()
	t.Setenv("HOME", home)
	script := "printf changed > '" + filepath.Join(home, "store") + "'\ncase \"$*\" in *--help*) printf 'Commands:\\n  remote  remote\\n';; *) printf value;; esac"
	s, _, _ := offlineTestSource(t, script, "")
	sub, parseErr := subject.Parse([]byte(pipelineSubject))
	if parseErr != nil {
		t.Fatal(parseErr)
	}
	sub["binary"] = "tool"
	sub["store"] = "store"
	sub["seed"] = "seed"
	seed := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "seed")
	if err := os.Mkdir(seed, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(seed, "store"), []byte("seed"), 0600); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	var saved store.Record
	var actual *offlineSource
	d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
		ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
		Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) },
		Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			var err error
			actual, err = newOfflineSource(p, w)
			if actual != nil {
				actual.guardAccountHome = account
			}
			return actual, func() error { return nil }, err
		},
		Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil },
		Collect: func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
			return collect.Collect(p, source, collect.Options{RunDirectory: actual.workspace.Path()})
		},
	}
	var out bytes.Buffer
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, &out)
	if err != nil || code == 70 {
		t.Fatalf("grade %d: %v", code, err)
	}
	ev := homeTestValue[strictjson.Array](t, homeTestValue[strictjson.Object](t, saved.JudgeInput)["evidence"])
	if len(ev) == 0 {
		t.Fatal("no judged evidence")
	}
	for _, v := range ev {
		e := homeTestValue[strictjson.Object](t, v)
		if e["outcome"] != "not_observed" || e["reason"] != "precondition_unmet" {
			t.Fatalf("guard not applied to evidence: %s", strictjson.Write(e))
		}
	}
	if len(saved.NextActions) == 0 {
		t.Fatal("no next actions")
	}
	foundCheckAction := false
	for _, v := range saved.NextActions {
		a := homeTestValue[strictjson.Object](t, v)
		text := homeTestValue[string](t, a["action"])
		if a["check_id"] != nil {
			foundCheckAction = true
		}
		if a["check_id"] != nil && !strings.Contains(text, "Path relative to home: store.") {
			t.Fatalf("wrong next action %s", strictjson.Write(a))
		}
	}
	if !foundCheckAction {
		t.Fatal("guard next action missing")
	}
	document := string(strictjson.Write(saved.Document())) + out.String()
	if strings.Contains(document, home) || strings.Contains(document, account) {
		t.Fatal("home path published")
	}
}
