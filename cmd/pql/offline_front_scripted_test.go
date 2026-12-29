//go:build scripted

package main

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
)

func TestOfflineTerminalApproval(t *testing.T) {
	// QE16 QE26

	saved := liveTerminalCheck
	t.Cleanup(func() { liveTerminalCheck = saved })
	for _, terminal := range []bool{false, true} {
		for _, answer := range []string{"yes\n", "Yes\n", "y\n", "\n", "", "yes \n", "yes"} {
			t.Run(answer+map[bool]string{true: "terminal", false: "pipe"}[terminal], func(t *testing.T) {
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				t.Cleanup(func() {
					if err := r.Close(); err != nil {
						t.Error(err)
					}
				})
				if _, err := w.WriteString(answer); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				liveTerminalCheck = func(f *os.File) bool {
					if f != r {
						t.Fatal("wrong input")
					}
					return terminal
				}
				var diagnostic bytes.Buffer
				err = approveOffline(commandOptions{Input: r, Diagnostic: &diagnostic}, grade.Planned{})
				approved := terminal && answer == "yes\n"
				if approved {
					if err != nil {
						t.Fatal(err)
					}
				} else {
					cause := "approval_missing"
					if terminal {
						cause = "approval_declined"
					}
					var refusal *grade.Error
					if !errors.As(err, &refusal) || refusal.Code != 2 || refusal.Rule != "QE26" || refusal.Cause != cause {
						t.Fatalf("%v", err)
					}
				}
				if terminal && !strings.Contains(diagnostic.String(), "Type yes:") {
					t.Fatal("no question")
				}
			})
		}
	}
}

func TestOfflineApprovalBeforeSyntheticStart(t *testing.T) {
	// QE26

	saved := liveTerminalCheck
	t.Cleanup(func() { liveTerminalCheck = saved })
	liveTerminalCheck = func(*os.File) bool { return true }
	for _, flag := range []bool{false, true} {
		s, log := remoteStartSource(t, "", 0)
		sub, parseErr := subject.Parse([]byte(pipelineSubject))
		if parseErr != nil {
			t.Fatal(parseErr)
		}
		sub["binary"] = "tool"
		file := filepath.Join(filepath.Dir(s.resolver.Subject.Executable), "subject.json")
		if err := os.WriteFile(file, strictjson.Write(sub), 0600); err != nil {
			t.Fatal(err)
		}
		r, w, err := os.Pipe()
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := r.Close(); err != nil {
				t.Error(err)
			}
		})
		if _, err := w.WriteString("yes\n"); err != nil {
			t.Fatal(err)
		}
		if err := w.Close(); err != nil {
			t.Fatal(err)
		}
		var diagnostic bytes.Buffer
		var actual *offlineSource
		d := grade.Dependencies{IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
			ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
			Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) },
			Judge:         judge.Judge, Write: func(store.Record) error { return nil },
			OfflineApproval: func(p grade.Planned) error {
				return approveOffline(commandOptions{Input: r, Diagnostic: &diagnostic, ApproveUnconfined: flag}, p)
			},
			Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
				for _, text := range []string{"own privileges", "credentials", "does not detect", "real data", "remote ones included", "Only the planted secret", "program from someone else"} {
					if !strings.Contains(diagnostic.String(), text) {
						t.Fatal("source constructed before warning:", text)
					}
				}
				if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
					t.Fatal("subject started before warning")
				}
				var err error
				actual, err = newOfflineSource(p, w)
				return actual, nil, err
			},
		}
		var out bytes.Buffer
		code, err := grade.Run(grade.Options{SubjectFile: file, Scope: []string{"conformance"}}, d, &out)
		if err != nil || code == 70 {
			t.Fatalf("code %d err %v", code, err)
		}
		if _, err := os.Stat(log); err != nil {
			t.Fatal("positive control did not start", err)
		}
	}
}
