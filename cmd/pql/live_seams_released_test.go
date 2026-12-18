//go:build !scripted

package main

import (
	"testing"
	"time"
)

func TestReleasedSteeringTrialTimeout(t *testing.T) {
	for _, seams := range [][]string{nil, {"trial-timeout=1"}} {
		o := commandOptions{Mode: "live", Seams: seams}
		if got := steeringTrialTimeout(o); got != 1200*time.Second {
			t.Fatalf("timeout=%s, want 1200s", got)
		}
	}
}

func TestReleasedTrialTimeoutSeamRefused(t *testing.T) {
	if err := validateLiveSeams(commandOptions{Mode: "live"}); err != nil {
		t.Fatal(err)
	}
	if err := validateLiveSeams(commandOptions{Mode: "live", Seams: []string{"trial-timeout=1"}}); err == nil || err.Error() != "test seams unavailable" {
		t.Fatalf("seam refusal=%v", err)
	}
}
