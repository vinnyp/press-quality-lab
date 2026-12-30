package main

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/judge"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestOfflineApprovalOrder(t *testing.T) {
	// QE26

	for _, fault := range []string{"none", "file", "baseline", "precheck", "anchor", "declined"} {
		t.Run(fault, func(t *testing.T) {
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
			o := grade.Options{SubjectFile: file, Scope: []string{"conformance"}, Anchor: fault == "anchor"}
			if fault == "file" {
				o.SubjectFile = file + "-absent"
			}
			if fault == "baseline" {
				o.Baseline = file + "-absent"
				o.BaselineSet = true
			}
			var result grade.Result
			questions, prechecks, starts := 0, 0, 0
			var diagnostic bytes.Buffer
			d := grade.Dependencies{Result: &result, IDs: func() (int, int) { return 1000, 1000 }, Stderr: io.Discard,
				ReadStoreRoot: func() (string, error) { return filepath.Join(t.TempDir(), "absent"), nil },
				Workspace:     func() (*throwaway.Workspace, error) { return throwaway.BeginAt(filepath.Join(t.TempDir(), "work")) },
				Judge: func(raw []byte) ([]byte, int) {
					prechecks++
					if fault == "precheck" {
						return []byte(`{"exit_code":2,"outcome":"rejected","rejected_by":"X1"}`), 2
					}
					return judge.Judge(raw)
				},
				OfflineApproval: func(p grade.Planned) error {
					questions++
					if prechecks != 1 {
						t.Fatal("question before precheck")
					}
					if fault == "declined" {
						return &grade.Error{Code: 2, Rule: "QE26", Cause: "approval_declined"}
					}
					return approveOffline(commandOptions{Input: strings.NewReader("yes\n"), Diagnostic: &diagnostic}, p)
				},
				Source: func(p grade.Planned, w *throwaway.Workspace) (observe.Source, func() error, error) {
					starts++
					source, err := newOfflineSource(p, w)
					return source, nil, err
				},
				Write: func(store.Record) error { t.Fatal("refusal stored result"); return nil },
			}
			var out bytes.Buffer
			code, err := grade.Run(o, d, &out)
			if code == 0 || err == nil || starts != 0 {
				t.Fatalf("%d %v starts=%d", code, err, starts)
			}
			if _, err := os.Stat(log); !errors.Is(err, os.ErrNotExist) {
				t.Fatal("subject started")
			}
			if fault == "none" || fault == "anchor" || fault == "declined" {
				cause := "approval_missing"
				if fault == "declined" {
					cause = "approval_declined"
				}
				if code != 2 || questions != 1 || result.Refusal["cause"] != cause || result.Refusal["rule"] != "QE26" {
					t.Fatalf("%d %v %v questions=%d", code, err, result.Refusal, questions)
				}
				if !strings.Contains(string(strictjson.Write(result.Report())), `"refusal":{"cause":"`+cause+`","rule":"QE26"}`) {
					t.Fatal("refusal missing from report")
				}
			} else if fault == "precheck" && (code != 2 || !strings.Contains(err.Error(), "X1: user caused pre-check rejection")) {
				t.Fatalf("wrong precheck rejection: %d %v", code, err)
			} else if questions != 0 || diagnostic.Len() != 0 {
				t.Fatal("asked before earlier fault")
			}
		})
	}
}
