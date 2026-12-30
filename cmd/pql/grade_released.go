//go:build !scripted

package main

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/named"
	"os"

	"github.com/spf13/cobra"
)

func liveApprovalTerminal(f *os.File) bool { return liveTerminal(f) }

func addTestEntryFlags(_ *cobra.Command, options *commandOptions) { options.Verifier = "real" }

func validateTestEntry(_ *cobra.Command, _ commandOptions) error { return nil }

func buildGradeSource(_ commandOptions, p grade.Planned, w *throwaway.Workspace, _ grade.Builder) (observe.Source, func() error, error) {
	source, err := newOfflineSource(p, w)
	return source, func() error { return nil }, err
}

// The released offline source needs no confinement builder.
func setProductionBuilder() {}

func prepareGradeDependencies(o commandOptions, d *grade.Dependencies) {
	d.BinaryCommit = binaryCommit
	if o.Mode == "offline" || o.Mode == "" {
		d.OfflineApproval = func(p grade.Planned) error { return approveOffline(o, p) }
	}
}

func useNamedStanding(o commandOptions) bool { return o.Mode == "live" || o.Mode == "replay" }

func selectedNamedList() []byte { return named.Bytes() }
