package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringRelayFaultStopsTrial(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, window := range []string{"lifetime", "call"} {
		for _, cause := range []string{"synthetic report failure", "recording_bound"} {
			name := window + "_failure"
			if cause == "recording_bound" {
				name = window + "_bound"
			}
			t.Run(name, func(t *testing.T) {
				o := base
				source := &liveCommandSource{}
				o.WatchCauses = func(report func(string)) func() { source.steeringEvidence = report; return func() {} }
				o.Gateway.Relay.Close = func(_ context.Context, f relaywire.Close) error {
					return &relaywire.InvocationFault{Invocation: f.Invocation, Cause: cause}
				}
				stopped := make(chan struct{})
				var once sync.Once
				a := &loggedTrialAgent{}
				a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
				a.send = func() (agent.Observations, error) {
					id := "trial:synthetic"
					if window == "call" {
						id += ":call:1"
					}
					if err := source.Observe(&relaywire.Fault{Invocation: id, Cause: cause}); err != nil {
						return agent.Observations{}, err
					}
					select {
					case <-stopped:
					case <-time.After(time.Second):
						t.Error("fault did not stop the running agent")
					}
					cost := "0.125"
					return agent.Observations{End: "result", Cost: &cost}, nil
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				var fault *relaywire.InvocationFault
				if !errors.As(err, &fault) {
					t.Fatalf("close fault lost: %v", err)
				}
				row := "gateway_failure"
				if cause == "recording_bound" {
					row = "request_bound"
				}
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: row, AfterEnd: false}}, nil)
			})
		}
	}
}

func TestSteeringRelayFaultBeforePrompt(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, step := range []string{"relay", "subject", "subject_list", "helper"} {
		t.Run(step, func(t *testing.T) {
			o := base
			source := &liveCommandSource{}
			o.WatchCauses = func(report func(string)) func() { source.steeringEvidence = report; return func() {} }
			fault := func() error {
				return source.Observe(&relaywire.Fault{Invocation: "trial:synthetic", Cause: "synthetic report failure"})
			}
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				t.Error("prompt was sent")
				return agent.Observations{End: "result"}, nil
			}}
			switch step {
			case "relay":
				o.Gateway.Relay.OpenReady = func(relaywire.Open) error { return fault() }
			case "subject":
				o.Gateway.Relay.BaseURL = func(string) string {
					if err := fault(); err != nil {
						t.Error(err)
					}
					return "http://127.0.0.1:1"
				}
			case "subject_list":
				o.BeforeAgent = func(*steeringGateway) error { return fault() }
			case "helper":
				a.launch = fault
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			var failure *agent.LaunchFailure
			want := "launch_" + step
			if step == "subject_list" {
				want = "launch_subject"
			}
			if !errors.As(err, &failure) || failure.Row != want || trial.Snapshot.End != "" {
				t.Fatalf("launch=%+v error=%v snapshot=%+v", failure, err, trial.Snapshot)
			}
		})
	}
}

func TestSteeringRelayUnknownClose(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, window := range []string{"lifetime", "call"} {
		t.Run(window, func(t *testing.T) {
			o := base
			closeFault := func(_ context.Context, f relaywire.Close) error {
				return &relaywire.InvocationFault{Invocation: f.Invocation, Cause: "unknown relay invocation"}
			}
			a := &loggedTrialAgent{}
			if window == "lifetime" {
				o.Gateway.Relay.Close = closeFault
			} else {
				o.Gateway.Relay.CloseCall = closeFault
			}
			a.send = func() (agent.Observations, error) {
				if window == "call" {
					if err := a.connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
						return agent.Observations{}, err
					}
					if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
						return agent.Observations{}, err
					}
					var b [1]byte
					if _, err := a.connection.Read(b[:]); err == nil {
						t.Error("unknown invocation served a result")
					}
				}
				return agent.Observations{End: "result"}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if !isSteeringEngineFault(err) {
				t.Fatalf("unknown close was scored: error=%v snapshot=%+v", err, trial.Snapshot)
			}
			if len(trial.Snapshot.Evidence) != 0 {
				t.Fatalf("engine fault added trial evidence: %+v", trial.Snapshot)
			}
		})
	}
}

func TestSteeringRelayUnknownDetached(t *testing.T) {
	source := &liveCommandSource{steeringEvidence: func(row string) { t.Errorf("engine fault reported as %s", row) }}
	err := source.Observe(&relaywire.Fault{Invocation: "trial:synthetic:call:1", Cause: "unknown relay invocation"})
	if !isSteeringEngineFault(err) {
		t.Fatalf("detached close was not an engine fault: %v", err)
	}
}
