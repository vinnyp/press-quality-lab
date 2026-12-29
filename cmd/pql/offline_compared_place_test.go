package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
)

// QT8 QH34: change a declared place after real collection in a test-owned account home.
func TestOfflineComparedPlaceDuringGrade(t *testing.T) {
	for _, name := range []string{"control", "changed"} {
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
				return actual, func() error { return nil }, nil
			}
			d.Collect = func(p plan.Plan, source observe.Source) ([]collect.Check, error) {
				checks, err := collect.Collect(p, source, collect.Options{RunDirectory: actual.workspace.Path()})
				if err == nil && name == "changed" {
					if err := os.WriteFile(filepath.Join(account, "data"), []byte("changed during grade"), 0600); err != nil {
						t.Fatal(err)
					}
				}
				return checks, err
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
			if name == "changed" {
				changedActions := 0
				for _, value := range saved.NextActions {
					action := requireFixtureType[strictjson.Object](t, value)
					if action["check_id"] == nil {
						continue
					}
					changedActions++
					if action["cause"] != "real_home_changed" || action["action"] != "Path relative to home: data. Stop every other program that uses the tool's own data, check that the subject reads its data only under `HOME`, and grade again." {
						t.Fatalf("wrong home change action: %s", strictjson.Write(action))
					}
				}
				if changedActions != len(evidence) {
					t.Fatalf("home actions=%d evidence=%d", changedActions, len(evidence))
				}
			}
			if name == "control" && held == 0 {
				t.Fatal("control measured nothing")
			}
		})
	}
}
