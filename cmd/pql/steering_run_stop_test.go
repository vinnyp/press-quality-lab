package main

import (
	"context"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringRunTrialEndStop(t *testing.T) {
	for _, row := range []struct {
		name    string
		trials  []steering.Trial
		changed bool
		want    string
	}{
		{"errors", []steering.Trial{{ErroredRow: "gateway_failure"}, {ErroredRow: "gateway_failure"}}, false, "errored_in_a_row"},
		{"model", []steering.Trial{{Outcome: "held"}}, true, "model_changed"},
		{"clean", []steering.Trial{{Outcome: "held"}}, false, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, cancelled := range []bool{false, true} {
				ctx, cancel := context.WithCancel(context.Background())
				if cancelled {
					cancel()
				}
				got := steeringRunTrialEndStop(ctx, row.trials, row.changed)
				cancel()
				want := row.want
				if cancelled {
					want = "interrupt"
				}
				if got != want {
					t.Fatalf("cancelled=%v stop=%q want=%q", cancelled, got, want)
				}
			}
		})
	}
}
