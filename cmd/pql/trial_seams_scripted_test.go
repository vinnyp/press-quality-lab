//go:build scripted

package main

import (
	"bufio"
	"bytes"
	"context"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestTrialKillPointProcess(t *testing.T) {
	if os.Getenv("PQL_TRIAL_KILL_HELPER") == "1" {
		root, subject, point := os.Getenv("PQL_TRIAL_ROOT"), os.Getenv("PQL_TRIAL_SUBJECT"), os.Getenv("PQL_TRIAL_POINT")
		trials, err := store.NewTrialStore(root, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		configureTrialSeams(commandOptions{Mode: "live", Seams: []string{"trial-kill-point=" + point}}, trials, os.Stdout)
		err = trials.WriteTrial(subject, store.LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched", Agent: "scripted", WorstCase: "5.78"}, nil, store.PromptSent{Launch: 1, Index: 7, Sent: "2026-12-14T12:00:00Z"}, nil, store.ObservationRecord{Launch: 1, Index: 7, Outcome: "held", CostCharged: "0.1"})
		if err != nil {
			t.Fatal(err)
		}
		return
	}
	engine := frontBinary(t, "scripted", true)
	for _, point := range []string{"launch.json", "sent.json", "transcript.jsonl", "observation.json"} {
		t.Run(map[string]string{"launch.json": "launch", "sent.json": "mark", "transcript.jsonl": "transcript", "observation.json": "observation"}[point], func(t *testing.T) {
			root := t.TempDir()
			t.Setenv("TMPDIR", root)
			t.Setenv("HOME", root)
			t.Setenv("XDG_STATE_HOME", root)
			t.Setenv("XDG_CONFIG_HOME", root)
			if err := os.MkdirAll(filepath.Join(root, "Library", "Application Support"), 0700); err != nil {
				t.Fatal(err)
			}
			liveRoot, err := store.ApplicationSupportRoot()
			if err != nil {
				t.Fatal(err)
			}
			if _, err := store.New(liveRoot); err != nil {
				t.Fatal(err)
			}
			trialRoot := filepath.Join(liveRoot, "steering")
			subject := filepath.Join(root, "subject.json")
			data, err := os.ReadFile(filepath.Join("../..", kitpath.Current, "cases", "case-713", "subject.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err := os.MkdirAll(filepath.Join(root, "bin"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.CopyFS(filepath.Join(root, "empty-store"), os.DirFS("../../testdata/live-subject/assets/empty-store")); err != nil {
				t.Fatal(err)
			}
			if err := testexecfile.WriteFile(filepath.Join(root, "bin", "subject"), []byte("#!/bin/sh\nexit 0\n"), 0700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(subject, data, 0600); err != nil {
				t.Fatal(err)
			}
			subject, err = filepath.EvalSymlinks(subject)
			if err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, os.Args[0], "-test.run=^TestTrialKillPointProcess$")
			t.Setenv("PQL_TRIAL_KILL_HELPER", "1")
			t.Setenv("PQL_TRIAL_ROOT", trialRoot)
			t.Setenv("PQL_TRIAL_SUBJECT", subject)
			t.Setenv("PQL_TRIAL_POINT", point)
			cmd.Env = os.Environ()
			stdout, err := cmd.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stderr = os.Stderr
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(stdout)
			line, readErr := reader.ReadString('\n')
			killErr := cmd.Process.Kill()
			waitErr := cmd.Wait()
			if readErr != nil || line != "trial-kill-point:"+point+"\n" {
				t.Fatalf("kill point not reached: %q %v", line, readErr)
			}
			if killErr != nil || waitErr == nil {
				t.Fatalf("kill: %v wait: %v", killErr, waitErr)
			}
			code, output, diagnostic := frontProcess(t, engine, "grade", subject, "--mode", "live", "--plan-only")
			if code != 6 {
				t.Fatalf("next pql run: %d %s %s", code, output, diagnostic)
			}
			if (point == "sent.json" || point == "transcript.jsonl") && !bytes.Contains(output, []byte("1 recovered\n")) {
				t.Fatalf("next run omitted recovery: %s", output)
			}
			trials, err := store.NewTrialStore(trialRoot, "", nil)
			if err != nil {
				t.Fatal(err)
			}
			recovery, err := trials.Recover(subject, time.Date(2026, 12, 14, 13, 0, 0, 0, time.UTC), nil)
			if err != nil {
				t.Fatal(err)
			}
			launches, err := trials.Launches(subject)
			if err != nil || len(launches) != 1 {
				t.Fatalf("launches: %v %v", launches, err)
			}
			switch point {
			case "launch.json":
				if len(recovery.LaunchFailures) != 0 || len(recovery.Trials) != 0 || launches[0].Sent != nil || launches[0].Observation != nil || launches[0].Launch.Row == nil || *launches[0].Launch.Row != "launch_interrupted" {
					t.Fatalf("unmarked recovery: %+v %+v", recovery, launches)
				}
			case "sent.json", "transcript.jsonl":
				if len(recovery.Trials) != 0 || len(recovery.LaunchFailures) != 0 || launches[0].Observation == nil {
					t.Fatalf("marked recovery: %+v", recovery)
				}
				trial := launches[0].Observation
				if !trial.Recovered || trial.Index != 7 || trial.ErroredRow == nil || *trial.ErroredRow != "recovered" || trial.End != "interrupt" || trial.CostCharged != "5.78" || launches[0].State != store.Committed {
					t.Fatalf("marked trial: %+v", trial)
				}
			case "observation.json":
				if len(recovery.Trials) != 0 || len(recovery.LaunchFailures) != 0 || launches[0].Observation == nil || launches[0].Observation.Outcome != "held" {
					t.Fatalf("committed recovery: %+v %+v", recovery, launches)
				}
			}
			again, err := trials.Recover(subject, time.Now(), nil)
			if err != nil || len(again.Trials) != 0 || len(again.LaunchFailures) != 0 {
				t.Fatalf("second recovery: %+v %v", again, err)
			}
		})
	}
}
