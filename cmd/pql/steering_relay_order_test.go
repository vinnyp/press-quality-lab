package main

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestTrialRelayFaultBetweenReads(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"before_prompt_defer", "before_prompt_check", "after_prompt"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			fault := &steeringEngineFault{errors.New("synthetic relay read fault")}
			var armed, failed atomic.Bool
			read := func() bool {
				if !armed.Load() {
					return false
				}
				return failed.Swap(true)
			}
			o.RelayEnded = read
			o.RelayError = func() error {
				if read() {
					return fault
				}
				return nil
			}
			o.WatchCauses = func(func(string)) func() {
				return func() {
					if phase != "before_prompt_check" {
						armed.Store(true)
					}
				}
			}
			o.BeforeSend = func(agent.SessionReport) error {
				if phase == "before_prompt_check" {
					armed.Store(true)
				}
				return nil
			}
			a := &loggedTrialAgent{}
			a.launch = func() error {
				if phase == "before_prompt_defer" {
					return errors.New("synthetic launch error")
				}
				return nil
			}
			a.send = func() (agent.Observations, error) { return agent.Observations{End: "result"}, nil }
			trial, err := runSteeringTrial(context.Background(), a, o)
			var launch *agent.LaunchFailure
			if !errors.Is(err, fault) || errors.As(err, &launch) {
				t.Errorf("error=%v launch=%+v; want engine fault without launch failure", err, launch)
			}
			if phase == "after_prompt" && trial.Snapshot.End != "result" {
				t.Errorf("end=%q want result", trial.Snapshot.End)
			}
			for _, evidence := range trial.Snapshot.Evidence {
				if evidence.Row == "relay_failure" {
					t.Errorf("stored relay failure: %+v", trial.Snapshot)
				}
			}
		})
	}
}

func TestSteeringStepTwoClosesLifetime(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"launch_row", "engine_fault"} {
		t.Run(kind, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			fault := &steeringEngineFault{errors.New("synthetic step two fault")}
			var held error
			o.RelayError = func() error { return held }
			var opened relaywire.Open
			o.Gateway.Relay.OpenReady = func(frame relaywire.Open) error {
				opened = frame
				if kind == "engine_fault" {
					held = fault
				} else {
					report("gateway_failure")
				}
				return nil
			}
			closes := 0
			o.Gateway.Relay.Close = func(_ context.Context, frame relaywire.Close) error {
				closes++
				if !opened.Lifetime || frame.Invocation != opened.Invocation || frame.Segment != opened.Segment {
					t.Errorf("close=%+v open=%+v", frame, opened)
				}
				report("api_retry") // Close can synchronously deliver a report under observeMu.
				return nil
			}
			a := &heldLaunchAgent{}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if closes != 1 {
				t.Errorf("lifetime closes=%d want 1", closes)
			}
			if a.launches != 0 || trial.Snapshot.End != "" {
				t.Errorf("continued launch: launches=%d snapshot=%+v", a.launches, trial.Snapshot)
			}
			var launch *agent.LaunchFailure
			if kind == "engine_fault" {
				if !errors.Is(err, fault) || errors.As(err, &launch) {
					t.Errorf("error=%v want engine fault", err)
				}
			} else if !errors.As(err, &launch) || launch.Row != "launch_relay" || launch.Step != 2 {
				t.Errorf("error=%v launch=%+v", err, launch)
			}
		})
	}
}
