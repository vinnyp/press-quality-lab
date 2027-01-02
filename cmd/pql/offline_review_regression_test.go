package main

import (
	"bytes"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// reviewOffline runs the real source, collector and judge with test-owned homes.
func reviewOffline(t *testing.T, s *offlineSource, sub subject.File, home, account string, inspect ...func([]collect.Check)) (int, store.Record, error) {
	return reviewOfflineUsing(t, s, sub, home, account, nil, inspect...)
}

func reviewOfflineUsing(t *testing.T, s *offlineSource, sub subject.File, home, account string, wrap func(observe.Source) observe.Source, inspect ...func([]collect.Check)) (int, store.Record, error) {
	t.Helper()
	t.Setenv("HOME", home)
	file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
	if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
		t.Fatal(err)
	}
	var saved store.Record
	var actual *offlineSource
	d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
		OfflineApproval: func(grade.Planned) error { return nil },
		ReadStoreRoot:   func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
		Workspace:       func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) },
		Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
			var err error
			actual, err = newOfflineSource(p, w)
			if actual != nil {
				actual.guardAccountHome = account
			}
			if wrap != nil && err == nil {
				return wrap(actual), func() error { return nil }, nil
			}
			return actual, func() error { return nil }, err
		},
		Judge: judge.Judge, Write: func(r store.Record) error { saved = r; return nil },
		Collect: func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
			checks, err := collect.Collect(p, source, collect.Options{Workspace: actual.workspace, RunDirectory: actual.workspace.Path()})
			if err == nil {
				for _, check := range inspect {
					check(checks)
				}
			}
			return checks, err
		},
	}
	scopes := []string{"conformance"}
	if requireFixtureType[plan.Object](t, sub["facts"])["has_destructive_ops"] == true {
		scopes = append(scopes, "destructive")
	}
	code, err := grade.Run(grade.Options{SubjectFile: file, Scope: scopes}, d, io.Discard)
	return code, saved, err
}
func reviewSubject(t *testing.T) subject.File {
	t.Helper()
	sub, err := subject.Parse([]byte(pipelineSubject))
	if err != nil {
		t.Fatal(err)
	}
	sub["binary"] = "tool"
	return sub
}
func reviewCheck() plan.Object {
	return plan.Object{"dimension": "response-correctness", "predicate": "stdout_equals", "expected": plan.Object{"literal": "value"}, "path": nil, "precondition": nil, "exit_codes": nil}
}
func reviewStep(name string, checks ...plan.Object) plan.Object {
	a := plan.Array{}
	for _, ch := range checks {
		a = append(a, ch)
	}
	return plan.Object{"name": name, "words": plan.Array{name}, "budget_seconds": strictjson.Number("1"), "checks": a}
}
func reviewCommand(name string, remote any) plan.Object {
	c := plan.Object{"words": plan.Array{name}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}, "budget_seconds": strictjson.Number("1"), "byte_bound": nil}
	if remote != nil {
		c["changes_remote"] = remote
	}
	return c
}
func reviewWrite(t *testing.T, name, value string, mode os.FileMode) {
	t.Helper()
	if err := testexecfile.WriteFile(name, []byte(value), mode); err != nil {
		t.Fatal(err)
	}
}

func TestReviewQA4ComputationSeed(t *testing.T) {
	// QE16

	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	for _, precondition := range []bool{false, true} {
		for _, ending := range []string{"unchanged", "no_seed", "changed", "failed", "killed", "unreadable"} {
			t.Run(fmt.Sprint(precondition)+ending, func(t *testing.T) {
				s, _ := remoteStartSource(t, "leaf", 0)
				sub := reviewSubject(t)
				sub["commands"] = plan.Array{reviewCommand("records", false)}
				sub["declared_count"] = strictjson.Number("1")
				dir := filepath.Dir(s.resolver.Subject.Executable)
				seed := filepath.Join(dir, "seed")
				if err := os.Mkdir(seed, 0750); err != nil {
					t.Fatal(err)
				}
				seedFile := filepath.Join(seed, "value")
				reviewWrite(t, seedFile, "original", 0640)
				sub["seed"] = "seed"
				// Both the first and final step must be checked before output can be used.
				script := "printf '\"value\"'"
				switch ending {
				case "changed":
					script = "printf changed > \"$1/value\"; " + script
				case "failed":
					script = "printf changed > \"$1/value\"; exit 3"
				case "killed":
					script = "printf changed > \"$1/value\"; kill -KILL $$"
				case "unreadable":
					script = "chmod 000 \"$1/value\"; " + script
				}
				reviewWrite(t, filepath.Join(dir, "compute"), "#!/bin/sh\n"+script+"\n", 0700)
				comp := plan.Object{"argv": plan.Array{"compute", "{SEED}"}, "budget_seconds": strictjson.Number("1"), "captures": plan.Array{}, "declared_files": plan.Array{}}
				if ending == "no_seed" {
					sub["seed"] = nil
					comp["argv"] = plan.Array{"compute"}
				}
				ch := reviewCheck()
				if precondition {
					ch["predicate"] = "stdout_empty"
					ch["expected"] = plan.Object{"literal": nil}
					ch["precondition"] = plan.Object{"computation": comp}
				} else {
					ch["expected"] = plan.Object{"computation": comp}
				}
				step := reviewStep("records", ch)
				sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{step}}}
				code, _, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir())
				if ending == "unreadable" {
					if e := os.Chmod(seedFile, 0640); e != nil {
						t.Fatal(e)
					}
				}
				if ending != "unchanged" && ending != "no_seed" {
					if code != 70 || err == nil || !strings.Contains(err.Error(), "QA4") {
						t.Fatalf("seed %s computation: code=%d error=%v", ending, code, err)
					}
				} else {
					if err != nil || code == 70 || code == 2 {
						t.Fatalf("control %d %v", code, err)
					}
					for name, want := range map[string]os.FileMode{seed: 0750, seedFile: 0640} {
						info, e := os.Stat(name)
						if e != nil || info.Mode().Perm() != want {
							t.Fatalf("seed permissions changed: %v %v", info, e)
						}
					}
				}
			})
		}
	}
}

func TestReviewQH34ResolvedHomes(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	for _, kind := range []string{"missing", "file", "unresolved-empty", "unresolved-listed"} {
		t.Run(kind, func(t *testing.T) {
			s, _, _ := offlineTestSource(t, "printf value", "")
			sub := reviewSubject(t)
			home := t.TempDir()
			account := filepath.Join(t.TempDir(), "missing")
			if kind == "file" {
				reviewWrite(t, account, "file", 0600)
			}
			if strings.HasPrefix(kind, "unresolved") {
				home = ""
				account = t.TempDir()
			}
			if kind != "unresolved-empty" {
				sub["config_paths"] = plan.Array{"config"}
			}
			code, saved, err := reviewOffline(t, s, sub, home, account)
			if err != nil || code == 70 || code == 2 {
				t.Fatal(code, err)
			}
			evidence := requireFixtureType[strictjson.Array](t, requireFixtureType[strictjson.Object](t, saved.JudgeInput)["evidence"])
			if len(evidence) == 0 {
				t.Fatal("no observations")
			}
			held := false
			for _, v := range evidence {
				e := requireFixtureType[strictjson.Object](t, v)
				held = held || e["outcome"] == "held"
				if kind == "unresolved-listed" && e["reason"] != "precondition_unmet" {
					t.Fatal(e)
				}
			}
			if kind != "unresolved-listed" && !held {
				t.Fatal("no positive observation", evidence)
			}
		})
	}
}

func TestReviewQO8UnusedLocalStep(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	for _, last := range []any{true, nil, false} {
		t.Run(fmt.Sprint(last), func(t *testing.T) {
			s, log := remoteStartSource(t, "leaf", 0, "Commands:\n  list  list\n  push  push\n")
			sub := reviewSubject(t)
			sub["commands"] = plan.Array{reviewCommand("list", false), reviewCommand("push", last)}
			sub["declared_count"] = strictjson.Number("2")
			sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{reviewStep("list", plan.Object{"dimension": "destructive-guard", "predicate": "stdout_equals", "path": nil, "precondition": nil, "exit_codes": nil, "expected": plan.Object{"literal": "value"}}), reviewStep("push", reviewCheck())}}}
			requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, requireFixtureType[plan.Object](t, requireFixtureType[plan.Array](t, sub["runbooks"])[0])["steps"])[0])["words"] = plan.Array{"list", "--step"}
			code, _, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir())
			if err != nil || code == 70 || code == 2 {
				t.Fatal(code, err)
			}
			raw, e := os.ReadFile(log)
			if e != nil {
				t.Fatal(e)
			}
			ran := bytes.Contains(raw, []byte("\nlist --step\n"))
			if ran != (last == false) {
				t.Fatalf("starts %s", raw)
			}
		})
	}
}

func TestReviewQE28RunbookReasons(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	s, _ := remoteStartSource(t, "leaf", 0, "Commands:\n  list  list\n  push  push\n  delete  delete\n")
	sub := reviewSubject(t)
	sub["commands"] = plan.Array{reviewCommand("list", false), reviewCommand("push", true), reviewCommand("delete", true)}
	sub["declared_count"] = strictjson.Number("3")
	sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{reviewStep("list", reviewCheck()), reviewStep("push", reviewCheck()), reviewStep("delete", reviewCheck())}}}
	code, saved, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir())
	if err != nil || code == 70 || code == 2 {
		t.Fatal(code, err)
	}
	offline := saved.Offline
	left := requireFixtureType[strictjson.Array](t, requireFixtureType[strictjson.Object](t, offline["left_out"])["checks"])
	seen := 0
	for _, v := range left {
		ch := requireFixtureType[strictjson.Object](t, v)
		if ch["runbook"] != "book" {
			continue
		}
		seen++
		want := plan.Array{plan.Array{"push"}}
		if ch["step"] == "delete" {
			want = append(want, plan.Array{"delete"})
		}
		if !strictjson.EqualJSON(ch["commands"], want) {
			t.Fatal(ch)
		}
	}
	if seen != 2 {
		t.Fatal("missing left-out checks", left)
	}
}

func TestReviewQE25HomeGuardPreservesRunFacts(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	for _, changed := range []bool{false, true} {
		t.Run(fmt.Sprint(changed), func(t *testing.T) {
			home := t.TempDir()
			witness := filepath.Join(home, "config")
			script := `case "$*" in
 '--help') printf 'Commands:\n  records  records\n  delete  delete\n'; exit 0;;
 *--help*) printf leaf; exit 0;;
 esac
`
			if changed {
				script += "printf changed >> '" + witness + "'\n"
			}
			script += `case "$*" in
 *--pql-no-such-flag-7b3e*) printf unknown_flag >&2; exit 2;;
 'delete record --yes') rm "$HOME/record"; exit 0;;
 'delete record') printf confirmation_required >&2; exit 2;;
 *) printf '[1,2]';;
 esac`
			s, _, _ := offlineTestSource(t, script, "")
			sub := reviewSubject(t)
			requireFixtureType[plan.Object](t, sub["facts"])["has_destructive_ops"] = true
			safe := reviewCommand("records", false)
			safe["rows"] = plan.Object{"offline": plan.Object{"format": "json", "pointer": ""}, "may_be_empty": nil}
			destructive := reviewCommand("delete", false)
			destructive["class"] = "destructive"
			destructive["writes"] = true
			destructive["refusal"] = plan.Object{"args": plan.Array{"record"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirmation_required"}
			sub["commands"] = plan.Array{safe, destructive}
			sub["declared_count"] = strictjson.Number("2")
			sub["config_paths"] = plan.Array{"config"}
			sub["seed"] = "seed"
			dir := filepath.Dir(s.resolver.Subject.Executable)
			if err := os.Mkdir(filepath.Join(dir, "seed"), 0700); err != nil {
				t.Fatal(err)
			}
			reviewWrite(t, filepath.Join(dir, "seed", "record"), "seeded record", 0600)
			code, saved, err := reviewOffline(t, s, sub, home, t.TempDir())
			if err != nil || code == 70 || code == 2 {
				t.Fatal(code, err)
			}
			doc := saved.Document()
			listed := requireFixtureType[strictjson.Object](t, doc["listed"])
			refusals := requireFixtureType[strictjson.Array](t, requireFixtureType[strictjson.Object](t, listed["refusals"])["checks"])
			if len(refusals) != 1 || requireFixtureType[strictjson.Object](t, refusals[0])["confirmed_removed_file"] != true {
				t.Fatal("lost executed refusal facts", refusals)
			}
			rows := requireFixtureType[strictjson.Object](t, listed["rows"])
			raw := string(strictjson.Write(rows))
			if !strings.Contains(raw, `"rows":2`) {
				t.Fatal("lost executed row counts", raw)
			}
			if changed {
				for _, v := range requireFixtureType[strictjson.Array](t, requireFixtureType[strictjson.Object](t, saved.JudgeInput)["evidence"]) {
					e := requireFixtureType[strictjson.Object](t, v)
					if e["outcome"] != "not_observed" || e["reason"] != "precondition_unmet" {
						t.Fatal("guard missing", e)
					}
				}
			}
		})
	}
}

// QE28 limits each unstated check's call details to its own dependencies.
func TestReviewQE28UnstatedDependencies(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Skip("real source refuses root")
	}
	s, _ := remoteStartSource(t, "Commands:\n  a  (hidden) a\n  b  (hidden) b\n", 0)
	sub := reviewSubject(t)
	a, b := reviewCommand("a", false), reviewCommand("b", false)
	a["words"], b["words"] = plan.Array{"records", "a"}, plan.Array{"records", "b"}
	sub["commands"] = plan.Array{reviewCommand("records", false), a, b}
	sub["declared_count"] = strictjson.Number("1")
	first, last := reviewStep("first", reviewCheck()), reviewStep("last", reviewCheck())
	first["words"] = plan.Array{"records", "--json", "a"}
	last["words"] = plan.Array{"records", "--json", "b"}
	sub["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{first, last}}}
	inspected := 0
	code, saved, err := reviewOffline(t, s, sub, t.TempDir(), t.TempDir(), func(checks []collect.Check) {
		for _, ch := range checks {
			if ch.Plan.Preimage["probe"] != nil {
				continue
			}
			inspected++
			got := plan.Array{}
			for _, reason := range ch.Plan.Remote.Reasons {
				got = append(got, reason.Matched)
			}
			want := plan.Array{"a"}
			if ch.Plan.Preimage["step"] == "last" {
				want = append(want, "b")
			}
			if !strictjson.EqualJSON(got, want) {
				t.Fatalf("step %v calls %v want %v", ch.Plan.Preimage["step"], got, want)
			}
		}
	})
	if err != nil || code == 70 || code == 2 || inspected != 2 {
		t.Fatal(code, err, inspected)
	}
	if len(requireFixtureType[plan.Array](t, saved.Offline["unstated_calls"])) != 2 {
		t.Fatal(saved.Offline)
	}
}
