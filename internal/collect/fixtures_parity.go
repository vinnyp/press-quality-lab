//go:build necessity_test

package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Options binds home preparation to the run workspace and reports fresh canaries.
type Options struct {
	Workspace     *throwaway.Workspace
	PathCreated   func(string)
	SeedDirectory string
	RunDirectory  string
	CanaryDrawn   func(string)
	AfterObserve  func(observe.Key, observe.Spec, observe.Run) error
	HomeFiles     []throwaway.NamedFile
}

func applyHomeFixtures(home string, o Options, workspace *throwaway.Workspace) error {
	return throwaway.WriteHomeFiles(home, o.HomeFiles, workspace)
}
func CollectWithOptions(p plan.Plan, source observe.Source, options Options) ([]Check, error) {
	return collectWithOptions(p, source, options)
}

func afterObserve(o Options, key observe.Key, spec observe.Spec, run observe.Run) error {
	if o.AfterObserve != nil {
		return o.AfterObserve(key, spec, run)
	}
	return nil
}
