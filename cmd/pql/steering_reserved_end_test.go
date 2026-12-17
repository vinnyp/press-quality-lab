package main

import (
	"context"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
)

func TestSteeringReservedEndEvidence(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []struct {
		name, end string
		evidence  []string
		valid     bool
	}{
		{"interrupt_operator", "interrupt", []string{"operator_interrupt"}, true},
		{"interrupt_gateway", "interrupt", []string{"gateway_failure"}, false},
		{"interrupt_model", "interrupt", []string{"model_service"}, false},
		{"interrupt_retry", "interrupt", []string{"api_retry"}, false},
		{"harness_gateway", "harness_stop", []string{"gateway_failure"}, true},
		{"harness_model", "harness_stop", []string{"model_service"}, true},
		{"harness_retry", "harness_stop", []string{"api_retry"}, false},
		{"harness_retry_gateway", "harness_stop", []string{"api_retry", "gateway_failure"}, true},
		{"harness_retry_model", "harness_stop", []string{"api_retry", "model_service"}, true},
		{"result_retry", "result", []string{"api_retry"}, true},
		{"turn_limit_retry", "turn_limit", []string{"api_retry"}, true},
		{"dollar_limit_retry", "dollar_limit", []string{"api_retry"}, true},
		{"timeout_retry", "timeout", []string{"api_retry"}, true},
		{"no_result_retry", "no_result", []string{"api_retry"}, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				return agent.Observations{End: row.end, Evidence: row.evidence}, nil
			}}
			trial, err := runSteeringTrial(context.Background(), a, base)
			if trial.Snapshot.End != row.end || len(trial.Snapshot.Evidence) == 0 {
				t.Fatalf("end or evidence lost: %+v error=%v", trial.Snapshot, err)
			}
			if row.valid {
				if err != nil {
					t.Fatal(err)
				}
			} else if !isSteeringEngineFault(err) || !strings.Contains(err.Error(), "has no supporting evidence row") {
				t.Fatalf("unsupported reserved end scored: %+v error=%v", trial.Snapshot, err)
			}
		})
	}
}
