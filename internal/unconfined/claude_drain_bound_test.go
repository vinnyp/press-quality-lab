package unconfined

import (
	"testing"
	"time"
)

func TestDrainBoundResolution(t *testing.T) {
	for _, c := range []struct {
		name string
		set  time.Duration
		want time.Duration
	}{
		{"zero is the default", 0, 10 * time.Millisecond},
		{"negative is the default", -time.Second, 10 * time.Millisecond},
		{"explicit value", 2 * time.Second, 2 * time.Second},
		{"small explicit value", time.Millisecond, time.Millisecond},
	} {
		t.Run(c.name, func(t *testing.T) {
			if got := (ClaudeOptions{PartialEnding: c.set}).drainBound(); got != c.want {
				t.Fatalf("bound %v, want %v", got, c.want)
			}
		})
	}
}
