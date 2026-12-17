//go:build scripted

package main

import (
	"errors"
	"os"
	"os/signal"
	"slices"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringStoreInterruptProcess(t *testing.T) {
	separator := slices.Index(os.Args, "--")
	if separator < 0 {
		return
	}
	steeringAgentFactory = func(data []byte) (steeringAgentDescription, error) {
		description, err := newSteeringAgent(data)
		if err != nil {
			return description, err
		}
		original := description.Transcript
		description.Transcript = func(index int, trial steeringTrial) ([]store.TranscriptLine, error) {
			lines, err := original(index, trial)
			if err != nil {
				return nil, err
			}
			arrived := make(chan os.Signal, 1)
			signal.Notify(arrived, syscall.SIGINT)
			defer signal.Stop(arrived)
			// This callback runs after runSteeringTrial returned, before publication.
			if err := syscall.Kill(os.Getpid(), syscall.SIGINT); err != nil {
				return nil, err
			}
			<-arrived
			// Allow the process signal handler to cancel the run before publication ends.
			// No trial is active here, so this cannot add operator_interrupt evidence.
			timer := time.NewTimer(100 * time.Millisecond)
			defer timer.Stop()
			<-timer.C
			if trial.Snapshot.End != "result" {
				return nil, errors.New("synthetic trial did not finish before storage")
			}
			return lines, nil
		}
		return description, nil
	}
	os.Exit(run(os.Args[separator+1:], os.Stdin, os.Stdout, os.Stderr))
}
