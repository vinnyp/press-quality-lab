//go:build !necessity_test

package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Options binds home preparation to the run workspace and reports fresh canaries.
type Options struct {
	Workspace     *throwaway.Workspace
	PathCreated   func(string)
	SeedDirectory string
	RunDirectory  string
	CanaryDrawn   func(string)
}

func applyHomeFixtures(string, Options, *throwaway.Workspace) error { return nil }

func afterObserve(Options, observe.Key, observe.Spec, observe.Run) error { return nil }
