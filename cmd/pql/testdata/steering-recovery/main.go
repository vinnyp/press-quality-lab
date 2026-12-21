// steering-recovery leaves durable offline trial state for crash tests.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func run() error {
	if len(os.Args) == 2 && os.Args[1] == "child" {
		if _, err := fmt.Fprintln(os.Stdout, "ready"); err != nil {
			return err
		}
		if _, err := fmt.Fprintln(os.Stdout, `{"type":"result","total_cost_usd":0.1}`); err != nil {
			return err
		}
		time.Sleep(30 * time.Second)
		return nil
	}
	if len(os.Args) != 5 {
		return fmt.Errorf("arguments required")
	}
	parent, root, phase, identity := os.Args[1], os.Args[2], os.Args[3], os.Args[4]
	workspace, err := throwaway.Create(parent)
	if err != nil {
		return err
	}
	start, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		return err
	}
	if err = workspace.Publish(throwaway.Process{PID: os.Getpid(), StartTime: start}); err != nil {
		return err
	}
	trials, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		return err
	}
	const subject = "/synthetic/recovery.json"
	if err = trials.WriteLaunch(subject, store.LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched", Agent: "claude-code", Index: 7, WorstCase: "0.5"}); err != nil {
		return err
	}
	executable, err := os.Executable()
	if err != nil {
		return err
	}
	child := exec.Command(executable, "child")
	child.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	output, err := child.StdoutPipe()
	if err != nil {
		return err
	}
	if err = child.Start(); err != nil {
		return err
	}
	reader := bufio.NewReader(output)
	ready, err := reader.ReadString('\n')
	if err != nil || ready != "ready\n" {
		return fmt.Errorf("child readiness failed")
	}
	// The result line is read in every phase so the child's write always completes before the engine can be killed.
	result, readErr := reader.ReadBytes('\n')
	if readErr != nil || !json.Valid(result) {
		return fmt.Errorf("result missing")
	}
	start, err = throwaway.ProcessStart(child.Process.Pid)
	if err != nil {
		return err
	}
	if identity == "reused" {
		start = "different-start-time"
	}
	if err = workspace.RecordGroup(throwaway.Process{PID: child.Process.Pid, StartTime: start}); err != nil {
		return err
	}
	if phase != "before_process" {
		if err = trials.WriteProcess(subject, 1, store.ProcessRecord{PGID: uint64(child.Process.Pid), Start: start}); err != nil {
			return err
		}
	}
	if phase == "after_prompt" || phase == "after_result" || phase == "after_observation" {
		if err = trials.WritePromptSent(subject, store.PromptSent{Launch: 1, Index: 7, Sent: "2026-12-18T12:00:00Z"}); err != nil {
			return err
		}
	}
	if phase == "after_result" || phase == "after_observation" {
		if _, err = trials.WriteTranscript(subject, 1, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(result)}}); err != nil {
			return err
		}
	}
	if phase == "after_observation" {
		if err = trials.WriteObservation(subject, store.ObservationRecord{Launch: 1, Index: 7, Outcome: "held", End: "result", CostCharged: "0.1"}); err != nil {
			return err
		}
	}
	if err = json.NewEncoder(os.Stdout).Encode(struct {
		Workspace string
		PID       int
	}{workspace.Path(), child.Process.Pid}); err != nil {
		return err
	}
	time.Sleep(30 * time.Second)
	return nil
}
func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(2)
	}
}
