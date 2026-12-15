package main

import (
	"context"
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestLaunchRelayFailure(t *testing.T) {
	for _, row := range []struct {
		name  string
		cause error
	}{{"ack_timeout", context.DeadlineExceeded}, {"relay_ended", errors.New("relay ended")}} {
		cause := row.cause
		t.Run(row.name, func(t *testing.T) {
			opens := 0
			trial, err := runSteeringTrial(context.Background(), nil, steeringTrialOptions{Launch: agent.LaunchOptions{Launch: 7, Prompt: "find-listing"}, Gateway: steeringGatewayOptions{Relay: steeringRelay{OpenReady: func(relaywire.Open) error { opens++; return cause }}}})
			var failure *agent.LaunchFailure
			if !errors.As(err, &failure) || failure.Row != "launch_relay" || failure.Step != 2 || !errors.Is(err, cause) || failure.Launch == nil || *failure.Launch != 7 || opens != 1 {
				t.Fatalf("relay launch failure: %+v opens=%d", err, opens)
			}
			if len(trial.Journal) != 0 || len(trial.Exchanges) != 0 {
				t.Fatalf("failed launch collected trial: %+v", trial)
			}
		})
	}
}
