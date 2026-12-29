//go:build !scripted

package main

import (
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/confine"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/named"
	"os"

	"github.com/spf13/cobra"
)

func liveApprovalTerminal(f *os.File) bool { return liveTerminal(f) }

func addTestEntryFlags(command *cobra.Command, options *commandOptions) {
	command.Flags().StringVar(&options.Verifier, "verifier", "real", "Network verifier")
	command.Flags().StringVar(&options.Host, "host", "", "Test host file")
	command.Flags().StringVar(&options.Behaviour, "behaviour", "", "Test recording file")
}

func validateTestEntry(command *cobra.Command, options commandOptions) error {
	if command.Flags().Changed("approve-unconfined") {
		return &usageError{errors.New("--approve-unconfined requires the unconfined offline source (not released yet)")}
	}
	if options.Verifier != "real" && options.Verifier != "scripted" {
		return &usageError{errors.New("unknown verifier")}
	}
	if options.Verifier == "scripted" || command.Flags().Changed("host") || command.Flags().Changed("behaviour") {
		return &rejectionError{2, "QT1", "test entry unavailable"}
	}
	return nil
}

func buildGradeSource(_ commandOptions, p grade.Planned, w *throwaway.Workspace, builder grade.Builder) (observe.Source, func() error, error) {
	source, err := confine.NewSource(p, p.Host, w, p.Launcher, builder)
	return source, func() error { return nil }, err
}

// setProductionBuilder is called only by main.
func setProductionBuilder() { productionBuilder = confine.ProductionBuilder() }

func prepareGradeDependencies(_ commandOptions, d *grade.Dependencies) { d.BinaryCommit = binaryCommit }

func selectedNamedList() []byte { return named.Bytes() }
