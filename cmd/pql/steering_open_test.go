package main

import (
	"errors"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestSteeringOpenError(t *testing.T) {
	failure := errors.New("synthetic relay end")
	for _, row := range []struct {
		name               string
		tool, ack, cleared bool
	}{
		{"SteeringAcknowledged", true, true, true},
		{"SteeringUnacknowledged", true, false, false},
		{"OtherAcknowledged", false, true, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ready := make(chan struct{})
			if row.ack {
				close(ready)
			}
			got := steeringOpenError(relaywire.Open{SteeringTool: row.tool}, ready, failure)
			if row.cleared {
				if got != nil {
					t.Fatalf("acknowledged steering open = %v want nil", got)
				}
				return
			}
			if got != failure {
				t.Fatalf("open = %v want relay end", got)
			}
		})
	}
}
