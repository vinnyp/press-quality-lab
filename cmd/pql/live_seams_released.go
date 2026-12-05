//go:build !scripted

package main

import (
	"fmt"
	"github.com/spf13/cobra"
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
