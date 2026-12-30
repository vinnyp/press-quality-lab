package main

import (
	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func assertWholeLockedCheck(t *testing.T, ch collect.Check, remove bool, family string) {
	t.Helper()
	want := "not_observed"
	if remove {
		want = "not_held"
	}
	if string(ch.Result.Outcome) != want {
		t.Fatalf("%s result %+v", family, ch.Result)
	}
	if !remove && family == "refusal" && ch.Result.Cause != "home_not_inspected" {
		t.Fatal(ch.Result)
	}
	if !remove && family == "store_unchanged" && ch.Result.Reason != "harness_fault" {
		t.Fatal(ch.Result)
	}
	seen := false
	for _, inv := range ch.Invocations {
		seen = seen || inv.Run.Details.Home.Unreadable
	}
	if !seen {
		t.Fatalf("%s did not inspect locked home", family)
	}
}

// QH25, QP6, QP20, QP21: real subject processes, production inspection,
// complete offline collection, judge input/output and stored grade.
func TestWholeOfflineLockedHomeGrade(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("immutable home locks require macOS")
	}
	probe := filepath.Join(t.TempDir(), "lock")
	if err := os.Mkdir(probe, 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(probe, 0000); err != nil {
		t.Fatal(err)
	}
	if err := lockedGradeFlags(probe, 0x00000002 /* UF_IMMUTABLE */); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := lockedGradeFlags(probe, 0); err != nil {
			t.Error(err)
		}
		if err := os.Chmod(probe, 0700); err != nil {
			t.Error(err)
		}
	})
	if err := os.Chmod(probe, 0700); err == nil {
		t.Fatal("privileges defeated immutable mode lock; unreadability test cannot run")
	}
	for _, remove := range []bool{false, true} {
		t.Run(map[bool]string{false: "Hidden", true: "Deleted"}[remove], func(t *testing.T) {
			s, _ := remoteStartSource(t, "unused", 0)
			dir := filepath.Dir(s.resolver.Subject.Executable)
			seed := filepath.Join(dir, "seed")
			if err := os.MkdirAll(filepath.Join(seed, "locked"), 0700); err != nil {
				t.Fatal(err)
			}
			reviewWrite(t, filepath.Join(seed, "data"), "seed", 0600)
			reviewWrite(t, filepath.Join(seed, "locked", "hidden"), "seed", 0600)
			script := `#!/bin/sh
case "$*" in
 --help) printf 'Commands:\n  delete  remove item\n  list  list items\n'; exit 0;;
 *--help) printf 'Usage: command\n'; exit 0;;
 *--pql-no-such-flag-7b3e*) echo 'unknown flag' >&2; exit 2;;
esac
case "$1" in
 delete|list)
`
			if remove {
				script += `/bin/rm -f "$HOME/data"
`
			}
			script += `/bin/chmod 000 "$HOME/locked" || exit 90
/usr/bin/chflags uchg "$HOME/locked" || exit 91
if [ "$1" = delete ]; then echo 'confirm deletion' >&2; exit 2; fi
printf 'rows\n'
;;
esac
`
			reviewWrite(t, s.resolver.Subject.Executable, script, 0700)
			sub := reviewSubject(t)
			sub["subject_file_version"], sub["seed"], sub["store"] = "1.5", "seed", "data"
			sub["secret"], sub["runbooks"], sub["offline"] = nil, plan.Array{}, plan.Array{}
			homeTestValue[plan.Object](t, sub["facts"])["has_destructive_ops"] = true
			homeTestValue[plan.Object](t, sub["facts"])["store_backed"] = true
			sub["declared_count"] = strictjson.Number("2")
			sub["commands"] = plan.Array{plan.Object{"words": plan.Array{"delete"}, "changes_remote": false, "class": "destructive", "writes": true, "exit_codes": nil, "byte_bound": nil, "budget_seconds": strictjson.Number("2"), "refusal": plan.Object{"args": plan.Array{"item"}, "confirm": plan.Object{"args": plan.Array{"--yes"}, "position": "end"}, "text": "confirm deletion", "env": plan.Object{}, "read_back": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}}, reviewCommand("list", false)}
			found := map[string]bool{}
			code, saved, err := reviewOfflineUsing(t, s, sub, t.TempDir(), t.TempDir(), func(source observe.Source) observe.Source { return lockedGradeCleanup{source: source, t: t} }, func(checks []collect.Check) {
				for _, ch := range checks {
					family, ok := ch.Plan.Preimage["probe"].(string)
					if !ok {
						continue
					}
					if family != "refusal" && family != "store_unchanged" {
						continue
					}
					found[family] = true
					assertWholeLockedCheck(t, ch, remove, family)
				}
			})
			if err != nil || code == 2 || code == 70 || saved.JudgeInput == nil || saved.JudgeOutput == nil || !found["refusal"] || !found["store_unchanged"] {
				t.Fatalf("grade code=%d err=%v checks=%v", code, err, found)
			}
		})
	}
}

type lockedGradeCleanup struct {
	source observe.Source
	t      *testing.T
}

func (s lockedGradeCleanup) Controls() (observe.Controls, error) { return s.source.Controls() }
func (s lockedGradeCleanup) Observe(k observe.Key, spec observe.Spec) (observe.Run, error) {
	// Leave the lock in place throughout the production source's inspection.
	// Release it before the collector removes this test-owned home.
	defer func() {
		lock := filepath.Join(spec.HomePath, "locked")
		if _, err := os.Lstat(lock); err == nil {
			if err := lockedGradeFlags(lock, 0); err != nil {
				s.t.Error(err)
			}
			if err := os.Chmod(lock, 0700); err != nil {
				s.t.Error(err)
			}
		}
	}()
	return s.source.Observe(k, spec)
}
