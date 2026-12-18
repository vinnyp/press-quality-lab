package main

import (
	"context"
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringRunTrialEndStopRunRows(t *testing.T) {
	for _, row := range []struct{ name, evidence, want string }{
		{"request_bound", "request_bound", "request_bound"},
		{"run_error", "relay_failure", "run_error"},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, cancelled := range []bool{false, true} {
				ctx, cancel := context.WithCancel(context.Background())
				if cancelled {
					cancel()
				}
				got := steeringRunTrialEndStop(ctx, []steering.Trial{{ErroredRow: row.evidence}}, false)
				cancel()
				want := row.want
				if cancelled {
					want = "interrupt"
				}
				if got != want {
					t.Fatalf("cancelled=%v got=%q want=%q", cancelled, got, want)
				}
			}
		})
	}
}

func TestSteeringPromptMarkFaultWithInterrupt(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fault := errors.New("synthetic prompt mark failure with interrupt")
	o.StorePromptSent = func() error { cancel(); return fault }
	sent := false
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		sent = true
		return agent.Observations{End: "result"}, nil
	}}
	trial, err := runSteeringTrial(ctx, a, o)
	var engine *steeringEngineFault
	var launch *agent.LaunchFailure
	if !errors.Is(err, fault) || !errors.As(err, &engine) || errors.As(err, &launch) || sent || trial.Snapshot.End != "" || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("mark fault classification: err=%v sent=%v snapshot=%+v", err, sent, trial.Snapshot)
	}
}
