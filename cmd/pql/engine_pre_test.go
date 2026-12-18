package main

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestTrialEngineFaultDuringLaunch(t *testing.T) {
	o := loggedTrialOptions(t)
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	var launching atomic.Bool
	var early atomic.Bool
	stopped := make(chan struct{})
	var once sync.Once
	a := &loggedTrialAgent{}
	a.launch = func() error {
		launching.Store(true)
		defer launching.Store(false)
		report("unknown")
		select {
		case <-stopped:
		case <-time.After(100 * time.Millisecond):
		}
		return nil
	}
	a.stop = func() error {
		if launching.Load() {
			early.Store(true)
		}
		once.Do(func() { close(stopped) })
		// Launch has returned before the ordinary teardown calls Stop.
		return nil
	}
	marks, sends := 0, 0
	o.StorePromptSent = func() error { marks++; return nil }
	a.send = func() (agent.Observations, error) { sends++; return agent.Observations{End: "result"}, nil }
	trial, err := runSteeringTrial(context.Background(), a, o)
	if early.Load() || !isSteeringEngineFault(err) || marks != 0 || sends != 0 || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("early=%t marks=%d sends=%d snapshot=%+v error=%v", early.Load(), marks, sends, trial.Snapshot, err)
	}
}

func TestTrialEngineRelayBeforePrompt(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, order := range []string{"before_agent", "watcher_first", "body_first", "before_send", "defer_only", "open_ready", "between_checks"} {
		t.Run(order, func(t *testing.T) {
			o := base
			fault := &relaywire.ClientFault{Err: &steeringEngineFault{errors.New("synthetic relay engine fault")}}
			var report func(string)
			var failed atomic.Bool
			o.WatchCauses = func(f func(string)) func() {
				report = f
				return func() {
					if order == "body_first" {
						report("relay_failure")
					}
				}
			}
			o.RelayEnded = func() bool { return failed.Load() }
			o.RelayError = func() error {
				if failed.Load() {
					return fault
				}
				return nil
			}
			o.Gateway.Relay.Close = func(context.Context, relaywire.Close) error { return o.RelayError() }
			o.Gateway.Relay.OpenReady = func(relaywire.Open) error {
				if order == "open_ready" {
					failed.Store(true)
				}
				return o.RelayError()
			}
			if order == "between_checks" {
				o.WatchReports = func(string, func([]relaywire.Exchange, []relaywire.Refusal)) func() {
					failed.Store(true)
					return func() {}
				}
			}
			marks, sends := 0, 0
			o.StorePromptSent = func() error { marks++; return nil }
			if order == "before_agent" {
				o.BeforeAgent = func(*steeringGateway) error { failed.Store(true); return nil }
			}
			a := &loggedTrialAgent{}
			a.launch = func() error {
				if order == "before_agent" || order == "open_ready" || order == "between_checks" {
					step := 3
					if order == "open_ready" {
						step = 2
					} else if order == "between_checks" {
						step = 4
					}
					t.Errorf("Claude Code started after a relay engine fault at step %d", step)
				}
				if order != "before_send" {
					failed.Store(true)
				}
				if order == "watcher_first" {
					report("relay_failure")
				}
				if order == "defer_only" {
					return errors.New("synthetic launch error")
				}
				return nil
			}
			o.BeforeSend = func(agent.SessionReport) error {
				if order == "before_send" {
					failed.Store(true)
				}
				return nil
			}
			a.send = func() (agent.Observations, error) { sends++; return agent.Observations{End: "result"}, nil }
			trial, err := runSteeringTrial(context.Background(), a, o)
			var launch *agent.LaunchFailure
			if !errors.Is(err, fault) || errors.As(err, &launch) || marks != 0 || sends != 0 || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 {
				t.Fatalf("marks=%d sends=%d snapshot=%+v error=%v", marks, sends, trial.Snapshot, err)
			}
			if errors.Is(err, errSteeringFaultHeld) {
				t.Fatalf("launch check marker reached the error: %v", err)
			}
			if n := strings.Count(err.Error(), "relay_fault"); n != 1 {
				t.Fatalf("fault text appears %d times: %v", n, err)
			}
		})
	}
}

func TestTrialEngineRelayReportGuard(t *testing.T) {
	o := loggedTrialOptions(t)
	fault := &relaywire.ClientFault{Err: &steeringEngineFault{errors.New("synthetic relay engine fault")}}
	var failed atomic.Bool
	var report func(string)
	o.RelayError = func() error {
		if failed.Load() {
			return fault
		}
		return nil
	}
	o.RelayEnded = func() bool { return failed.Load() }
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	stopped := make(chan struct{})
	var once sync.Once
	a := &loggedTrialAgent{}
	a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
	a.send = func() (agent.Observations, error) {
		failed.Store(true)
		report("relay_failure")
		select {
		case <-stopped:
		case <-time.After(2 * time.Second):
			t.Error("relay engine fault did not stop Send")
		}
		return agent.Observations{}, nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 || a.evidenceStops.Load() == 0 {
		t.Fatalf("snapshot=%+v stops=%d error=%v", trial.Snapshot, a.evidenceStops.Load(), err)
	}
}

func TestTrialEngineRelayDeferSingleRead(t *testing.T) {
	o := loggedTrialOptions(t)
	finalizing, reads := false, 0
	fault := &relaywire.ClientFault{Err: &steeringEngineFault{errors.New("synthetic relay engine fault")}}
	o.Gateway.Relay.Close = func(context.Context, relaywire.Close) error { finalizing = true; return nil }
	o.RelayError = func() error {
		if !finalizing {
			return nil
		}
		reads++
		if reads > 1 {
			return fault
		}
		return nil
	}
	o.RelayEnded = func() bool { return false }
	launchErr := errors.New("synthetic launch failure")
	a := &loggedTrialAgent{launch: func() error { return launchErr }}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if reads != 1 || !errors.Is(err, launchErr) || errors.Is(err, fault) || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("reads=%d snapshot=%+v error=%v", reads, trial.Snapshot, err)
	}
}
