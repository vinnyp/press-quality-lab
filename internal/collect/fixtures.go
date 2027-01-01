package collect

import (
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
