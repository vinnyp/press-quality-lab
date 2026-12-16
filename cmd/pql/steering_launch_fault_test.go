package main

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestSteeringLaunchSetupFaults(t *testing.T) {
	fault := errors.New("synthetic transient-store open fault")
	for _, row := range []struct {
		name       string
		open       error
		home, want string
		launch     bool
	}{
		{"environment", nil, "relative", "home must be absolute", false},
		{"transient_store", &steeringEngineFault{fault}, "relative", fault.Error(), false},
		{"relay", errors.New("synthetic relay open fault"), "relative", "synthetic relay open fault", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			closed := 0
			o := steeringTrialOptions{Gateway: steeringGatewayOptions{Environment: unconfined.Settings{Home: row.home}, Relay: steeringRelay{
				OpenReady: func(relaywire.Open) error { return row.open },
				Close:     func(context.Context, relaywire.Close) error { closed++; return nil },
				BaseURL:   func(string) string { return "http://127.0.0.1:1" },
			}}}
			trial, err := runSteeringTrial(context.Background(), nil, o)
			var failure *agent.LaunchFailure
			if err == nil || !strings.Contains(err.Error(), row.want) || errors.As(err, &failure) != row.launch {
				t.Fatalf("setup fault classification: %v; launch=%v, want %v", err, failure, row.launch)
			}
			if row.launch && failure.Row != "launch_relay" {
				t.Fatalf("relay failure row = %s", failure.Row)
			}
			if row.name == "environment" && closed != 1 {
				t.Fatalf("opened segment not closed: %d", closed)
			}
			if trial.Observations.Text != "" {
				t.Fatal("prompt sent after setup fault")
			}
		})
	}
}
