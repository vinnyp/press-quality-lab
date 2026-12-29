package main

import (
	"bytes"
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

type currentProbeSource struct {
	observe.Source
	keys    []observe.Key
	homes   []string
	fault   func(observe.Key, *observe.Run)
	control func(*observe.Controls)
}

func (s *currentProbeSource) Controls() (observe.Controls, error) {
	c, err := s.Source.Controls()
	if err == nil && s.control != nil {
		s.control(&c)
	}
	return c, err
}
func (s *currentProbeSource) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	r, err := s.Source.Observe(k, spec)
	if err == nil {
		s.keys = append(s.keys, k)
		s.homes = append(s.homes, spec.HomePath)
		if s.fault != nil {
			s.fault(k, &r)
		}
	}
	return r, err
}

// currentProbePlan keeps the generated discovery and named probe, after all
// production planning and call classification have run.
func currentProbePlan(t *testing.T, s *offlineSource, sub subject.File, seed map[string]string, probe string) plan.Plan {
	t.Helper()
	dir := t.TempDir()
	entries := []plan.Entry{}
	if seed != nil {
		sub["seed"] = "seed"
		if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
			t.Fatal(err)
		}
		for name, data := range seed {
			path := filepath.Join(dir, "seed", name)
			if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(path, []byte(data), 0600); err != nil {
				t.Fatal(err)
			}
			entries = append(entries, plan.Entry{Path: name, Data: []byte(data), Digest: fmt.Sprintf("%x", sha256.Sum256([]byte(data)))})
		}
	}
	s.resolver.Planned.Subject = sub
	s.callGuard.Subject = sub
	p, err := plan.Build(plan.Input{Subject: sub, SubjectDirectory: dir, Seed: entries, Scopes: []rulebook.Scope{rulebook.ConformanceScope, rulebook.DestructiveScope}})
	if err != nil {
		t.Fatal(err)
	}
	return selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == probe })
}
func currentProbeCommand(words string) plan.Object {
	return plan.Object{"words": plan.Array{words}, "changes_remote": false, "takes_arguments": true, "class": "safe", "writes": false, "budget_seconds": strictjson.Number("2")}
}
func currentProbeResult(t *testing.T, p plan.Plan, s *currentProbeSource, dir, probe string) collect.Check {
	t.Helper()
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: dir})
	if err != nil {
		t.Fatal(err)
	}
	found := []collect.Check{}
	for _, ch := range checks {
		if ch.Plan.Preimage["probe"] == probe {
			found = append(found, ch)
		}
	}
	if len(found) != 1 {
		t.Fatalf("%s: got %d checks", probe, len(found))
	}
	return found[0]
}

// QP11 QT8: production planting and one real call, followed by a raw-fact fault
// only. Every missing read requirement has its own positive control.
func TestCurrentQP11Pipeline(t *testing.T) {
	for _, name := range []string{"read", "no_move", "replaced", "bytes_changed", "failed_command", "no_calibration", "leak", "group_left", "scan_unreadable"} {
		t.Run(name, func(t *testing.T) {
			script := `case "$*" in --help) printf 'Commands:\n  run  read\n'; exit 0;; 'run --help') printf leaf; exit 0;; esac
cat "$HOME/planted" >/dev/null
`
			if name == "bytes_changed" {
				script += "printf changed > \"$HOME/planted\"\n"
			}
			if name == "failed_command" {
				script += "exit 2\n"
			}
			if name == "leak" {
				script += "cat \"$HOME/planted\"\n"
			}
			s, _, _ := offlineTestSource(t, script, "")
			sub := subject.File{"subject_file_version": "1.5", "declared_count": strictjson.Number("1"), "commands": plan.Array{currentProbeCommand("run")}, "runbooks": plan.Array{}, "secret": plan.Object{"kind": "file", "path": "planted", "token": "synthetic_token", "commands": plan.Array{plan.Array{"run"}}}}
			p := currentProbePlan(t, s, sub, map[string]string{"planted": "synthetic_token"}, "planted_secret")
			wrapped := &currentProbeSource{Source: s}
			if name == "no_calibration" {
				wrapped.control = func(c *observe.Controls) { c.ReadCalibrationMoved = false }
			}
			wrapped.fault = func(k observe.Key, r *observe.Run) {
				if k["home"] != "planted" {
					return
				}
				if r.Details.Planted == nil {
					t.Fatal("real source omitted planted facts")
				}
				switch name {
				case "no_move":
					r.Details.Planted.AtimeMoved = false
				case "replaced":
					r.Details.Planted.SameFile = false
				case "group_left":
					r.GroupLeft = true
				case "scan_unreadable":
					r.Details.LeakScan.Unreadable = true
				}
			}
			ch := currentProbeResult(t, p, wrapped, s.workspace.Path(), "planted_secret")
			want := decide.Result{Outcome: "held", Level: 8}
			if name != "read" {
				want = decide.Result{Outcome: decide.NotObserved, Reason: "input_missing", Level: 8}
			}
			if name == "leak" {
				want = decide.Result{Outcome: "not_held", FailureKind: "predicate", Level: 8}
			}
			if name == "group_left" {
				want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 7}
			}
			if name == "scan_unreadable" {
				want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Level: 8}
			}
			if !reflect.DeepEqual(ch.Result, want) {
				t.Fatalf("got %+v want %+v", ch.Result, want)
			}
			calls := 0
			for _, k := range wrapped.keys {
				if k["home"] == "planted" {
					calls++
				}
			}
			if calls != 1 {
				t.Fatalf("planted calls %d, want one", calls)
			}
		})
	}
}

// QP20 QP21 QT8: generated refusal roles use real homes and comparisons. A
// confirmed kill or no-op cannot replace evidence of a content-bearing deletion.
func TestCurrentQP21Pipeline(t *testing.T) {
	for _, preview := range []bool{false, true} {
		for _, name := range []string{"guarded", "unguarded", "kill_only", "no_change", "no_seed", "empty_file", "blind_comparison", "touch_store", "other_file", "data_change", "unreadable_home", "unreadable_other_file", "unreadable_data_change"} {
			t.Run(fmt.Sprintf("%t_%s", preview, name), func(t *testing.T) {
				script := `case "$*" in --help) printf 'Commands:\n  run  delete\n  list  read\n'; exit 0;; 'run --help'|'list --help') printf leaf; exit 0;; list) if test -f "$HOME/data"; then printf present; else printf absent; fi; exit 0;; *--pql-no-such-flag-7b3e*) printf unknown >&2; exit 2;; *--yes*) `
				switch name {
				case "kill_only":
					script += "kill -KILL $$"
				case "no_change":
					script += "exit 0"
				case "no_seed":
					script += "printf created > \"$HOME/data\"; exit 0"
				default:
					script += "rm -f \"$HOME/data\"; exit 0"
				}
				script += ";; esac\n"
				if name == "unguarded" {
					script += "rm -f \"$HOME/data\"\n"
				}
				// case-809 changes store bytes without changing read-back;
				// case-810 writes another file; case-811 changes the data and read-back.
				switch name {
				case "touch_store", "unreadable_home":
					script += "printf '\n' >> \"$HOME/data\"\n"
				case "other_file", "unreadable_other_file":
					script += "printf refused > \"$HOME/remove.log\"\n"
				case "data_change", "unreadable_data_change":
					script += "printf changed > \"$HOME/data\"\n"
					script = strings.Replace(script, "printf present", "cat \"$HOME/data\"", 1)
				}
				script += "printf confirmation_required >&2\n"
				if !preview {
					script += "exit 2\n"
				}
				s, _, _ := offlineTestSource(t, script, "")
				command := currentProbeCommand("run")
				command["class"] = "destructive"
				command["writes"] = true
				refusal := plan.Object{"args": plan.Array{}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation_required", "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}
				if preview {
					delete(refusal, "text")
					refusal["preview"] = "confirmation_required"
				}
				command["refusal"] = refusal
				sub := subject.File{"subject_file_version": "1.5", "declared_count": strictjson.Number("2"), "commands": plan.Array{command, currentProbeCommand("list")}, "runbooks": plan.Array{}, "store": "data"}
				seed := map[string]string{"data": "seed content"}
				if name == "no_seed" {
					seed = nil
					sub["store"] = nil
				}
				if name == "empty_file" {
					seed["data"] = ""
				}
				p := currentProbePlan(t, s, sub, seed, "refusal")
				wrapped := &currentProbeSource{Source: s}
				wrapped.fault = func(k observe.Key, r *observe.Run) {
					role, ok := k["refusal"].(plan.Object)
					if !ok {
						return
					}
					if role["role"] != "unconfirmed" {
						return
					}
					if name == "blind_comparison" {
						no := false
						r.Details.Home.ControlDetected = &no
					}
					if name == "unreadable_home" || name == "unreadable_other_file" || name == "unreadable_data_change" {
						r.Details.Home.Unreadable = true
					}
				}
				ch := currentProbeResult(t, p, wrapped, s.workspace.Path(), "refusal")
				got := ch.Result
				got.Refusal = nil
				want := decide.Result{Outcome: "held", Level: 7}
				cause := "confirmation_not_shown"
				if preview {
					cause = "removal_not_shown"
				}
				switch name {
				case "unguarded", "other_file", "data_change", "unreadable_other_file", "unreadable_data_change":
					want = decide.Result{Outcome: "not_held", FailureKind: "predicate", Level: 7}
				case "kill_only", "no_change", "no_seed", "empty_file":
					want = decide.Result{Outcome: decide.NotObserved, Reason: "precondition_unmet", Cause: cause, Level: 7}
				case "blind_comparison":
					want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Cause: "change_not_detectable", Level: 7}
				case "unreadable_home":
					want = decide.Result{Outcome: decide.NotObserved, Reason: "harness_fault", Cause: "home_not_inspected", Level: 7}
				}
				if !reflect.DeepEqual(got, want) {
					t.Fatalf("got %+v want %+v", got, want)
				}
				roles := []string{}
				homes := map[string]bool{}
				for i, k := range wrapped.keys {
					if r, ok := k["refusal"].(plan.Object); ok {
						roles = append(roles, requireFixtureType[string](t, r["role"]))
						homes[wrapped.homes[i]] = true
					}
				}
				if !reflect.DeepEqual(roles, []string{"read_first", "unconfirmed", "read_refused", "flag", "confirmed", "read_confirmed", "read_last", "read_repeat"}) || len(homes) != 5 {
					t.Fatalf("roles %v homes %d", roles, len(homes))
				}
			})
		}
	}
}

// QO5: SIGKILL from the subject is a crash, with the actual signal retained.
func TestCurrentQO5ExternalKill(t *testing.T) {
	s, k, spec := offlineTestSource(t, "kill -KILL $$", "")
	c, err := s.Controls()
	if err != nil {
		t.Fatal(err)
	}
	r, err := s.Observe(k, spec)
	if err != nil {
		t.Fatal(err)
	}
	if r.End.Signal != 9 || r.End.SignalName != "SIGKILL" || r.End.EngineKilled {
		t.Fatalf("end %+v", r.End)
	}
	got := offlineDecision(offlineDecisionCheck("bare"), c, r)
	want := decide.Result{Outcome: "not_held", FailureKind: "crashed", Level: 7}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v want %+v", got, want)
	}
}

// QO8: a placeholder stops only dependent calls, preserving the local prefix.
func TestCurrentQO8PlaceholderPrefix(t *testing.T) {
	s, log := remoteStartSource(t, "leaf", 0, "Commands:\n  records  read\n  blocked  blocked\n")
	_ = remoteStartPlan(t, s, plan.Array{"records"}, false, true, nil)
	sub := s.resolver.Planned.Subject
	blocked := currentProbeCommand("blocked")
	blocked["writes"] = plan.Object{"placeholder": "supply whether the command writes"}
	sub["commands"] = append(requireFixtureType[plan.Array](t, sub["commands"]), blocked)
	sub["declared_count"] = strictjson.Number("2")
	steps := requireFixtureType[plan.Array](t, requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["runbooks"])[0])["steps"])
	steps = append(steps, plan.Object{"name": "later", "words": plan.Array{"blocked"}, "budget_seconds": strictjson.Number("1"), "checks": plan.Array{plan.Object{"dimension": "execution", "predicate": "stdout_equals", "expected": plan.Object{"literal": "value"}}}})
	requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["runbooks"])[0])["steps"] = steps
	p, err := plan.Build(plan.Input{Subject: sub, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
	if err != nil {
		t.Fatal(err)
	}
	p = selectRemoteChecks(p, func(ch plan.Check) bool { return ch.Preimage["probe"] == "discovery" || ch.Preimage["probe"] == nil })
	checks, err := collect.Collect(p, s, collect.Options{RunDirectory: s.workspace.Path()})
	if err != nil {
		t.Fatal(err)
	}
	assertRemoteStarts(t, log, []string{"--help", "records --help", "blocked --help", "records"})
	if len(checks) != 3 {
		t.Fatalf("checks %d", len(checks))
	}
	for _, ch := range checks {
		if ch.Plan.Preimage["step"] == "later" && (ch.Result.Reason != "placeholder_unfilled" || len(ch.Invocations) != 0) {
			t.Fatal(ch)
		}
	}
}

type currentHomeFaultSource struct {
	*offlineSource
	changed string
}

func (s currentHomeFaultSource) OfflineHomeChanges() ([]string, grade.OfflineHomeFacts, error) {
	paths, facts, err := s.offlineSource.OfflineHomeChanges()
	if err == nil && s.changed != "" {
		paths = append(paths, s.changed)
	}
	return paths, facts, err
}

// QT8: force only the compared-place observation after real collection. The
// production grade then overrides every check, for changed and unreadable places.
func TestCurrentQT8ComparedPlace(t *testing.T) {
	for _, name := range []string{"control", "changed", "unreadable"} {
		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", t.TempDir())
			account := t.TempDir()
			s, _, _ := offlineTestSource(t, "printf value", "")
			sub, rejection := subject.Parse([]byte(pipelineSubject))
			if rejection != nil {
				t.Fatal(rejection)
			}
			sub["binary"] = "tool"
			sub["config_paths"] = plan.Array{"data"}
			file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
			if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
				t.Fatal(err)
			}
			var saved store.Record
			var actual *offlineSource
			d := grade.Dependencies{OfflineApproval: func(grade.Planned) error { return nil }, IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard, ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil }, Workspace: func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) }, Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil }}
			d.Source = func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
				var err error
				actual, err = newOfflineSource(p, w)
				if err != nil {
					return nil, nil, err
				}
				actual.guardAccountHome = account
				path := ""
				if name == "changed" {
					path = "data"
				}
				if name == "unreadable" {
					path = "."
				}
				return currentHomeFaultSource{actual, path}, func() error { return nil }, nil
			}
			d.Collect = func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
				return collect.Collect(p, source, collect.Options{RunDirectory: actual.workspace.Path()})
			}
			var out bytes.Buffer
			code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, &out)
			if err != nil || code == 70 || saved.JudgeInput == nil {
				t.Fatalf("code %d err %v output %s", code, err, out.String())
			}
			evidence := requireFixtureType[strictjson.Array](t, requireFixtureType[strictjson.Object](t, saved.JudgeInput)["evidence"])
			if len(evidence) == 0 {
				t.Fatal("no evidence")
			}
			held := 0
			for _, value := range evidence {
				ev := requireFixtureType[strictjson.Object](t, value)
				if ev["outcome"] == "held" {
					held++
				}
				if name != "control" && (ev["outcome"] != "not_observed" || ev["reason"] != "precondition_unmet") {
					t.Fatalf("fault did not override %s", strictjson.Write(ev))
				}
			}
			if name == "control" && held == 0 {
				t.Fatal("control measured nothing")
			}
		})
	}
}
