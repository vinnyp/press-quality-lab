package main

import (
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestSteeringKilledTrialRecovery(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "recovery")
	suitebuild.Build(t, "cmd/pql/testdata/steering-recovery", "", binary)
	for _, phase := range []string{"before_process", "after_process", "after_prompt", "after_result", "after_observation"} {
		for _, identity := range []string{"matching", "reused"} {
			for _, recoveryPath := range []string{"workspace", "process_record"} {
				if recoveryPath == "process_record" && (phase == "before_process" || phase == "after_observation") {
					continue
				}
				t.Run(phase+"_"+identity+"_"+recoveryPath, func(t *testing.T) {
					parent := t.TempDir()
					if err := os.Chmod(parent, 0700); err != nil {
						t.Fatal(err)
					}
					root := filepath.Join(t.TempDir(), "trials")
					engine := exec.Command(binary, parent, root, phase, identity)
					engine.Env = []string{"PATH=/usr/bin:/bin"}
					output, err := engine.StdoutPipe()
					if err != nil {
						t.Fatal(err)
					}
					engine.Stderr = os.Stderr
					if err = engine.Start(); err != nil {
						t.Fatal(err)
					}
					reaped := false
					t.Cleanup(func() {
						if !reaped {
							if err := engine.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
								t.Error(err)
							}
							var exit *exec.ExitError
							if err := engine.Wait(); err != nil && !errors.As(err, &exit) {
								t.Error(err)
							}
						}
					})
					pipe, ok := output.(*os.File)
					if !ok {
						t.Fatal("stdout is not a pipe")
					}
					if err = pipe.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
						t.Fatal(err)
					}
					var state struct {
						Workspace string
						PID       int
					}
					if err = json.NewDecoder(output).Decode(&state); err != nil {
						t.Fatal(err)
					}
					start, err := throwaway.ProcessStart(state.PID)
					if err != nil {
						t.Fatal(err)
					}
					t.Cleanup(func() {
						current, err := throwaway.ProcessStart(state.PID)
						if errors.Is(err, os.ErrNotExist) {
							return
						}
						if err != nil {
							t.Error(err)
							return
						}
						if current != start {
							return
						}
						if err := throwaway.EndGroup(state.PID); err != nil {
							t.Error(err)
						}
					})
					// A live owner protects the same workspace and child.
					if err = throwaway.Sweep(parent, throwaway.ProcessStart); err != nil {
						t.Fatal(err)
					}
					if _, err = os.Stat(state.Workspace); err != nil {
						t.Fatal(err)
					}
					if gone, err := throwaway.GroupEnded(state.PID); err != nil || gone {
						t.Fatal("positive control child absent", err)
					}
					if err = engine.Process.Kill(); err != nil {
						t.Fatal(err)
					}
					err = engine.Wait()
					reaped = true
					var exit *exec.ExitError
					if !errors.As(err, &exit) {
						t.Fatal("engine was not killed", err)
					}
					trials, err := store.NewTrialStore(root, "", nil)
					if err != nil {
						t.Fatal(err)
					}
					const subject = "/synthetic/recovery.json"
					recoverTrial := func() store.Recovery {
						recovered, err := trials.Recover(subject, time.Date(2026, 12, 18, 13, 0, 0, 0, time.UTC), func(p store.ProcessRecord) (bool, error) { return unconfined.StopOrphan(p.PGID, p.Start) })
						if err != nil {
							t.Fatal(err)
						}
						return recovered
					}
					var recovered store.Recovery
					if recoveryPath == "process_record" {
						recovered = recoverTrial()
						gone, err := throwaway.GroupEnded(state.PID)
						if err != nil || gone != (identity == "matching") {
							t.Fatalf("process record group ended=%t error=%v", gone, err)
						}
					}
					var diagnostics strings.Builder
					if err = throwaway.Sweep(parent, throwaway.ProcessStart, throwaway.SweepOptions{End: throwaway.EndSteeringGroup, Report: &diagnostics}); err != nil {
						t.Fatal(err)
					}
					if _, err = os.Stat(state.Workspace); !errors.Is(err, os.ErrNotExist) {
						t.Fatal("workspace survived", err)
					}
					gone, err := throwaway.GroupEnded(state.PID)
					if err != nil || gone != (identity == "matching") {
						t.Fatalf("sweep group ended=%t error=%v", gone, err)
					}
					if recoveryPath == "workspace" {
						recovered = recoverTrial()
					}
					switch phase {
					case "before_process", "after_process":
						if len(recovered.LaunchFailures) != 1 || len(recovered.Trials) != 0 {
							t.Fatal("unmarked classification", recovered)
						}
						launch, err := trials.ReadLaunch(subject, 1)
						if err != nil || launch.Status != "launch_failed" || launch.Row == nil || *launch.Row != "launch_interrupted" {
							t.Fatal("launch classification", launch, err)
						}
						if _, err = trials.ReadObservation(subject, 1); !errors.Is(err, os.ErrNotExist) {
							t.Fatal("unmarked observation", err)
						}
						if _, err = trials.ReadPromptSent(subject, 1); !errors.Is(err, os.ErrNotExist) {
							t.Fatal("unmarked index consumed", err)
						}
					case "after_prompt", "after_result":
						if len(recovered.Trials) != 1 || len(recovered.LaunchFailures) != 0 {
							t.Fatal("marked classification", recovered)
						}
						observation, err := trials.ReadObservation(subject, 1)
						if err != nil || !observation.Recovered || observation.Index != 7 || observation.End != "interrupt" || observation.ErroredRow == nil || *observation.ErroredRow != "recovered" || observation.CostCharged != "0.5" || observation.Transcript != nil || observation.Calls != nil || observation.CostReported != nil {
							t.Fatal("recovered observation", observation, err)
						}
					case "after_observation":
						if len(recovered.Trials) != 0 || len(recovered.LaunchFailures) != 0 {
							t.Fatal("committed result recovered", recovered)
						}
						observation, err := trials.ReadObservation(subject, 1)
						if err != nil || observation.Recovered || observation.Outcome != "held" || observation.End != "result" || observation.CostCharged != "0.1" {
							t.Fatal("committed result changed", observation, err)
						}
					}
					again, err := trials.Recover(subject, time.Now(), nil)
					if err != nil || len(again.Trials) != 0 || len(again.LaunchFailures) != 0 {
						t.Fatal("recovery repeated", again, err)
					}
					if identity == "reused" {
						current, err := throwaway.ProcessStart(state.PID)
						if err != nil || current != start {
							t.Fatal("reused process changed", err)
						}
						if gone, err := throwaway.GroupEnded(state.PID); err != nil || gone {
							t.Fatal("reused process stopped", err)
						}
						if !strings.Contains(diagnostics.String(), "not signalled") {
							t.Fatal("missing identity diagnostic")
						}
					}
					entries, err := os.ReadDir(parent)
					if err != nil || len(entries) != 0 {
						t.Fatal("workspace contents remain", err)
					}
				})
			}
		}
	}
}
