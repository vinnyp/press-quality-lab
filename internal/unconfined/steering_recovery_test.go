package unconfined_test

import (
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestRecoveryStopsLiveGroup(t *testing.T) {
	for _, matching := range []bool{false, true} {
		name := "reused_identity"
		if matching {
			name = "matching_identity"
		}
		t.Run(name, func(t *testing.T) {
			child := exec.Command("/bin/sh", "-c", "trap 'printf terminated' TERM; printf ready; while :; do sleep 1; done")
			output, err := child.StdoutPipe()
			if err != nil {
				t.Fatal(err)
			}
			child.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
			if err := child.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			t.Cleanup(func() {
				if !waited {
					if err := throwaway.EndGroup(child.Process.Pid); err != nil {
						t.Error(err)
					}
					var exit *exec.ExitError
					if err := child.Wait(); err != nil && !errors.As(err, &exit) {
						t.Error(err)
					}
				}
			})
			pipe, ok := output.(*os.File)
			if !ok {
				t.Fatal("stdout is not a file pipe")
			}
			if err := pipe.SetReadDeadline(time.Now().Add(10 * time.Second)); err != nil {
				t.Fatal(err)
			}
			ready := make([]byte, 5)
			if _, err := io.ReadFull(output, ready); err != nil || string(ready) != "ready" {
				t.Fatalf("helper not ready: %q %v", ready, err)
			}
			start, err := throwaway.ProcessStart(child.Process.Pid)
			if err != nil {
				t.Fatal(err)
			}
			recorded := start
			if !matching {
				recorded = "another-start"
			}
			trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
			if err != nil {
				t.Fatal(err)
			}
			const path = "/synthetic/subject.json"
			if err := trials.WriteLaunch(path, store.LaunchRecord{Launch: 1, SubjectFile: path, Status: "launched", WorstCase: "5.78"}); err != nil {
				t.Fatal(err)
			}
			if err := trials.WriteProcess(path, 1, store.ProcessRecord{PGID: uint64(child.Process.Pid), Start: recorded}); err != nil {
				t.Fatal(err)
			}
			if err := trials.WritePromptSent(path, store.PromptSent{Launch: 1, Index: 3, Sent: "2026-12-14T12:00:00Z"}); err != nil {
				t.Fatal(err)
			}
			stopping := time.Now()
			recovery, err := trials.Recover(path, time.Now(), func(p store.ProcessRecord) (bool, error) { return unconfined.StopOrphan(p.PGID, p.Start) })
			if err != nil || len(recovery.Trials) != 1 || recovery.Trials[0].Index != 3 || recovery.Trials[0].CostCharged != "5.78" {
				t.Fatalf("recovery: %+v %v", recovery, err)
			}
			if matching {
				text, readErr := io.ReadAll(output)
				if readErr != nil || string(text) != "terminated" || time.Since(stopping) < 2*time.Second {
					t.Fatalf("stop order/grace: output=%q elapsed=%v error=%v", text, time.Since(stopping), readErr)
				}
				err = child.Wait()
				waited = true
				status, ok := child.ProcessState.Sys().(syscall.WaitStatus)
				if err == nil || !ok || status.Signal() != syscall.SIGKILL {
					t.Fatalf("matching group survived: %v %v", child.ProcessState, err)
				}
			} else {
				var status syscall.WaitStatus
				reaped, waitErr := syscall.Wait4(child.Process.Pid, &status, syscall.WNOHANG, nil)
				if reaped > 0 {
					waited = true
					if err := child.Process.Release(); err != nil {
						t.Error(err)
					}
				}
				if waitErr != nil || reaped != 0 {
					t.Fatalf("reused group exited: pid=%d status=%v error=%v", reaped, status, waitErr)
				}
				current, err := throwaway.ProcessStart(child.Process.Pid)
				if err != nil || current != start {
					t.Fatalf("reused identity signaled: %s %v %+v", current, err, recovery)
				}
			}
		})
	}
}
