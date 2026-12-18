package main

import (
	"context"
	"errors"
	"strings"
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
	for _, kind := range []string{"launch_row", "engine_fault", "relay_ended", "relay_cancelled", "relay_engine_fault", "close_pending"} {
		t.Run(kind, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			fault := &steeringEngineFault{errors.New("synthetic step two fault")}
			relayFault := &relaywire.ClientFault{Err: fault}
			relayExit := &relaywire.ClientFault{Err: errors.New("synthetic relay exit")}
			relayCancelled := &relaywire.ClientEnd{Err: context.Canceled}
			var held, ended error
			o.RelayError = func() error { return held }
			o.RelayEnded = func() bool { return ended != nil }
			var opened relaywire.Open
			o.Gateway.Relay.OpenReady = func(frame relaywire.Open) error {
				opened = frame
				switch kind {
				case "engine_fault":
					held = fault
				case "relay_ended":
					// The relay ends right after acknowledging the open.
					ended = relayExit
				case "relay_cancelled":
					ended = relayCancelled
				case "relay_engine_fault":
					ended, held = relayFault, relayFault
				default:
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
				switch kind {
				case "relay_ended", "relay_cancelled", "relay_engine_fault":
					return ended // The real client answers every call with its end.
				case "close_pending":
					return errors.New("close already pending") // A plain error the client returns.
				}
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
			switch kind {
			case "engine_fault", "relay_engine_fault":
				if !errors.Is(err, fault) || errors.As(err, &launch) {
					t.Errorf("error=%v want engine fault", err)
				}
				if n := strings.Count(err.Error(), "relay_fault"); kind == "relay_engine_fault" && n != 1 {
					t.Errorf("relay_fault appears %d times: %v", n, err)
				}
			case "close_pending":
				if !isSteeringEngineFault(err) || !strings.Contains(err.Error(), "close already pending") {
					t.Errorf("error=%v want engine fault holding the failed close", err)
				}
			default:
				if isSteeringEngineFault(err) || !errors.As(err, &launch) || launch.Row != "launch_relay" || launch.Step != 2 {
					t.Errorf("error=%v launch=%+v", err, launch)
				}
			}
		})
	}
}

func TestSteeringStepThreeClosesLifetime(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, kind := range []string{"relay_ended", "relay_cancelled", "close_pending"} {
		t.Run(kind, func(t *testing.T) {
			o := base
			o.Gateway.Subject.Args = []string{"no-such-command"} // The subject's server fails to start.
			closes := 0
			o.Gateway.Relay.Close = func(_ context.Context, frame relaywire.Close) error {
				closes++
				switch kind {
				case "relay_ended":
					return &relaywire.ClientFault{Err: errors.New("synthetic relay exit")}
				case "relay_cancelled":
					return &relaywire.ClientEnd{Err: context.Canceled}
				}
				return errors.New("close already pending")
			}
			a := &heldLaunchAgent{}
			_, err := runSteeringTrial(context.Background(), a, o)
			if closes != 1 || a.launches != 0 {
				t.Errorf("closes=%d launches=%d", closes, a.launches)
			}
			var launch *agent.LaunchFailure
			if kind == "close_pending" {
				if !isSteeringEngineFault(err) || !strings.Contains(err.Error(), "close already pending") {
					t.Errorf("error=%v want engine fault holding the failed close", err)
				}
			} else if isSteeringEngineFault(err) || !errors.As(err, &launch) {
				t.Errorf("error=%v launch=%+v want a launch failure", err, launch)
			}
		})
	}
}
