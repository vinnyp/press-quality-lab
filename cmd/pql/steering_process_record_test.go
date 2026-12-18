package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestSteeringProcessRecord(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, name := range []string{"Started", "IsolationFailure", "BeforeStart", "WriteFailure"} {
		t.Run(name, func(t *testing.T) {
			controls := []string{launchInitialize, launchStatus, launchUsage}
			if name == "IsolationFailure" {
				controls[0] = strings.Replace(launchInitialize, `"output_style":"default"`, `"output_style":"custom"`, 1)
			}
			f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
			root := filepath.Join(t.TempDir(), "trials")
			trials, err := store.NewTrialStore(root, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			const subject = "/synthetic/process.json"
			commit := steeringPromptCommit{trials: trials, path: subject, launch: store.LaunchRecord{Launch: 1}}
			if err := trials.WriteLaunch(subject, store.LaunchRecord{Launch: 1}); err != nil {
				t.Fatal(err)
			}
			called := false
			fault := errors.New("synthetic process write failure")
			f.options.Started = func(pgid int, start string) error {
				called = true
				actual, e := throwaway.ProcessStart(pgid)
				if e != nil || actual != start || pgid != f.agent.processPID {
					t.Fatalf("process identity mismatch: %v", e)
				}
				if _, e = trials.ReadPromptSent(subject, 1); !errors.Is(e, os.ErrNotExist) {
					t.Fatalf("prompt marked before process: %v", e)
				}
				if name == "WriteFailure" {
					return fault
				}
				return commit.StoreProcess(pgid, start)
			}
			if name == "BeforeStart" {
				f.agent.copy.Digest = strings.Repeat("0", 64)
			}
			_, err = f.launch(t)
			switch name {
			case "Started":
				if err != nil {
					t.Fatal(err)
				}
			case "WriteFailure":
				if !errors.Is(err, fault) || !isSteeringEngineFault(err) {
					t.Fatalf("write failure lost: %v", err)
				}
			default:
				if err == nil {
					t.Fatal("launch unexpectedly succeeded")
				}
			}
			record, readErr := trials.ReadProcess(subject, 1)
			if name == "BeforeStart" || name == "WriteFailure" {
				if called != (name == "WriteFailure") || !errors.Is(readErr, os.ErrNotExist) {
					t.Fatalf("unexpected process record: called=%t error=%v", called, readErr)
				}
			} else if !called || readErr != nil || record.PGID != uint64(f.agent.processPID) || record.Start == "" {
				t.Fatalf("process record missing: called=%t record=%+v error=%v", called, record, readErr)
			}
			if _, e := trials.ReadPromptSent(subject, 1); !errors.Is(e, os.ErrNotExist) {
				t.Fatalf("unexpected prompt mark: %v", e)
			}
			if err := f.agent.Stop(); err != nil {
				t.Fatal(err)
			}
			f.cleaned(t)
		})
	}
}
