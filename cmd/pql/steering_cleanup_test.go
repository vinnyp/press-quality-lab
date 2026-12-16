package main

import (
	"errors"
	"fmt"
	"testing"
)

func TestSteeringRelayCleanupKeepsOtherErrors(t *testing.T) {
	relayFault := fmt.Errorf("relay failure: %w", errors.New("synthetic relay fault"))
	teardown := errors.New("synthetic teardown failure")
	for _, row := range []struct {
		name        string
		input, want error
	}{
		{"OnlyRelay", relayFault, nil},
		{"WrappedRelay", fmt.Errorf("close: %w", relayFault), nil},
		{"WrappedJoin", fmt.Errorf("close: %w", errors.Join(relayFault, teardown)), teardown},
		{"JoinedWrapped", errors.Join(fmt.Errorf("close: %w", relayFault), teardown), teardown},
		{"OnlyTeardown", teardown, teardown},
		{"Joined", errors.Join(relayFault, errors.Join(teardown, relayFault)), teardown},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := steeringRelayCloseError(row.input, relayFault)
			if row.want == nil {
				if got != nil {
					t.Fatalf("cleanup = %v want nil", got)
				}
				return
			}
			if !errors.Is(got, row.want) || errors.Is(got, relayFault) {
				t.Fatalf("cleanup = %v want only %v", got, row.want)
			}
		})
	}
}
