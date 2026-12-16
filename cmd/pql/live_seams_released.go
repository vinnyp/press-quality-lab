//go:build !scripted

package main

import (
	"fmt"
	"github.com/spf13/cobra"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"time"
)

// Register only to give QL58's classified refusal, never a test capability.
func addLiveSeamFlag(cmd *cobra.Command, o *commandOptions) {
	cmd.Flags().StringArrayVar(&o.Seams, "seam", nil, "Test seam (refused)")
}
func validateLiveSeams(o commandOptions) error {
	if len(o.Seams) != 0 {
		return fmt.Errorf("test seams unavailable")
	}
	return nil
}
func liveAccountHome(commandOptions) string { return "" }

func configureLiveSeams(o commandOptions, _ *relaywire.Config) error { return validateLiveSeams(o) }

func liveKnownFastOver(commandOptions) bool { return false }

func scriptedSteeringFlags() bool { return false }

func newSteeringAgent([]byte) (agent.Agent, error) {
	return nil, fmt.Errorf("steering agent unavailable")
}
func configureSteeringAgent(*grade.Dependencies) {}

func steeringNow(commandOptions) time.Time { return time.Now() }

func configureSteeringClock(commandOptions, *grade.Dependencies) {}
