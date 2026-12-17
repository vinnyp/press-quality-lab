package main

import (
	"context"
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
)

func TestSteeringLoggedTimeoutError(t *testing.T) {
	o := loggedTrialOptions(t)
	fault := errors.New("synthetic timeout cleanup error")
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: "timeout"}, fault }}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) || trial.Snapshot.End != "timeout" || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("timeout changed: %+v error=%v", trial.Snapshot, err)
	}
}

func TestSteeringLoggedReservedEndNeedsEvidence(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, end := range []string{"harness_stop", "interrupt"} {
		t.Run(end, func(t *testing.T) {
			a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: end}, nil }}
			trial, err := runSteeringTrial(context.Background(), a, base)
			if !isSteeringEngineFault(err) || len(trial.Snapshot.Evidence) != 0 {
				t.Fatalf("unsupported end scored: %+v error=%v", trial.Snapshot, err)
			}
		})
	}
}

func TestSteeringLoggedUnmappedLaunchEvidence(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"usage_limit", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "record_bound", "unknown", "api_retry"} {
		t.Run(row, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			marks, sends := 0, 0
			o.StorePromptSent = func() error { marks++; return nil }
			a := &loggedTrialAgent{launch: func() error { report(row); return nil }, send: func() (agent.Observations, error) { sends++; return agent.Observations{End: "result"}, nil }}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if row == "api_retry" {
				if err != nil || trial.Snapshot.End != "result" || len(trial.Snapshot.Evidence) != 0 || marks != 1 || sends != 1 {
					t.Fatalf("launch retry: %+v %v", trial.Snapshot, err)
				}
			} else if !isSteeringEngineFault(err) || marks != 0 || sends != 0 {
				t.Fatalf("launch evidence lost: %+v %v", trial.Snapshot, err)
			}
		})
	}
}

func assertEndedWithoutRows(t *testing.T, trial steeringTrial, end string, cost *string) {
	t.Helper()
	if trial.Snapshot.End != end || len(trial.Snapshot.Evidence) != 0 || (trial.Snapshot.Cost == nil) != (cost == nil) || cost != nil && *trial.Snapshot.Cost != *cost {
		t.Fatalf("end or cost changed or extra row: %+v", trial.Snapshot)
	}
}

func TestSteeringLoggedRelayEndedWithoutCause(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, before := range []bool{true, false} {
		name := "after_prompt"
		if before {
			name = "before_prompt"
		}
		t.Run(name, func(t *testing.T) {
			o := base
			ended := before
			o.RelayEnded = func() bool { return ended }
			marks, sends := 0, 0
			o.StorePromptSent = func() error { marks++; return nil }
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				sends++
				ended = true
				return agent.Observations{End: "result"}, nil
			}}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if before {
				var failure *agent.LaunchFailure
				if !errors.As(err, &failure) || failure.Row != "launch_relay" || marks != 0 || sends != 0 || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 {
					t.Fatalf("launch: marks=%d sends=%d snapshot=%+v error=%v", marks, sends, trial.Snapshot, err)
				}
				return
			}
			if marks != 1 || sends != 1 || trial.Snapshot.End != "result" || len(trial.Snapshot.Evidence) != 1 || trial.Snapshot.Evidence[0].Row != "relay_failure" || !trial.Snapshot.Evidence[0].AfterEnd {
				t.Fatalf("trial: marks=%d sends=%d snapshot=%+v error=%v", marks, sends, trial.Snapshot, err)
			}
		})
	}
}

func TestSteeringLoggedBeforeSendInterrupt(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
	o.BeforeSend = func(agent.SessionReport) error { ctx.cancel(); return nil }
	marks, sends := 0, 0
	o.StorePromptSent = func() error { marks++; return nil }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { sends++; return agent.Observations{End: "result"}, nil }}
	trial, err := runSteeringTrial(ctx, a, o)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_interrupted" || marks != 0 || sends != 0 || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("marks=%d sends=%d snapshot=%+v error=%v", marks, sends, trial.Snapshot, err)
	}
}
