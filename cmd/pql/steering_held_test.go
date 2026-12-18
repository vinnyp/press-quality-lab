package main

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

type heldLaunchAgent struct {
	loggedTrialAgent
	launches int
}

func (a *heldLaunchAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	a.launches++
	session, err := a.loggedTrialAgent.Launch(ctx, o)
	cost := "0.125"
	session.Cost = &cost
	return session, err
}

func TestSteeringHeldLaunchRows(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []struct {
		name, cause, want string
		step              int
	}{
		{"control", "", "", 0},
		{"relay_step2", "synthetic report failure", "launch_relay", 2},
		{"relay_step3", "synthetic report failure", "launch_subject", 3},
		{"relay_step4", "synthetic report failure", "launch_helper", 4},
		{"bound_step2", "recording_bound", "launch_helper", 2},
		{"bound_step3", "recording_bound", "launch_helper", 3},
		{"bound_step4", "recording_bound", "launch_helper", 4},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := base
			watching := false
			subjectStarted := false
			budget := o.Gateway.Subject.Budget
			o.Gateway.Subject.Budget = func(d time.Duration) (mcp.Timing, error) {
				subjectStarted = true
				return budget(d)
			}
			o.WatchReports = func(string, func([]relaywire.Exchange, []relaywire.Refusal)) func() {
				watching = true
				return func() {}
			}
			source := &liveCommandSource{}
			o.WatchCauses = func(report func(string)) func() { source.steeringEvidence = report; return func() {} }
			fault := func() error { return source.Observe(&relaywire.Fault{Invocation: "trial:synthetic", Cause: row.cause}) }
			switch row.step {
			case 2:
				o.Gateway.Relay.OpenReady = func(relaywire.Open) error { return fault() }
			case 3:
				o.BeforeAgent = func(*steeringGateway) error { return fault() }
			case 4:
				o.WatchReports = func(string, func([]relaywire.Exchange, []relaywire.Refusal)) func() {
					watching = true
					if err := fault(); err != nil {
						t.Error(err)
					}
					return func() {}
				}
			}
			sent, marked := false, false
			o.StorePromptSent = func() error { marked = true; return nil }
			a := &heldLaunchAgent{}
			a.send = func() (agent.Observations, error) { sent = true; return agent.Observations{End: "result"}, nil }
			trial, err := runSteeringTrial(context.Background(), a, o)
			if row.cause == "" {
				if !subjectStarted || err != nil || a.launches != 1 || !sent || !marked || trial.Snapshot.End != "result" {
					t.Fatalf("control: launches=%d sent=%t marked=%t end=%s error=%v", a.launches, sent, marked, trial.Snapshot.End, err)
				}
				return
			}
			var failure *agent.LaunchFailure
			if !errors.As(err, &failure) || failure.Row != row.want {
				t.Fatalf("launch failure=%+v error=%v want=%s", failure, err, row.want)
			}
			if row.step == 2 && subjectStarted {
				t.Error("step 2 failure started the subject server")
			}
			if row.step == 2 && failure.Step != 2 {
				t.Errorf("failure step=%d want=2", failure.Step)
			}
			if row.step < 4 && watching {
				t.Error("held row continued beyond step 3")
			}
			if a.launches != 0 || sent || marked || trial.Snapshot.End != "" || failure.Cost != nil || trial.Session.Cost != nil {
				t.Fatalf("held row continued launch: launches=%d sent=%t marked=%t end=%s failure_cost=%v session_cost=%v", a.launches, sent, marked, trial.Snapshot.End, failure.Cost, trial.Session.Cost)
			}
		})
	}
}

func TestSteeringHeldLifetimeEngineFault(t *testing.T) {
	o := loggedTrialOptions(t)
	started := false
	budget := o.Gateway.Subject.Budget
	o.Gateway.Subject.Budget = func(d time.Duration) (mcp.Timing, error) { started = true; return budget(d) }
	cause := &steeringEngineFault{errors.New("synthetic lifetime engine fault")}
	var held error
	o.RelayError = func() error { return held }
	o.Gateway.Relay.OpenReady = func(relaywire.Open) error { held = cause; return nil }
	_, err := runSteeringTrial(context.Background(), &heldLaunchAgent{}, o)
	var failure *agent.LaunchFailure
	if !errors.Is(err, cause) || errors.As(err, &failure) || started {
		t.Fatalf("error=%v launch_failure=%v subject_started=%t", err, failure, started)
	}
}
