package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"golang.org/x/sys/unix"
)

// PrepareExecutableForTest uses the builder's copy path before any launch.
func PrepareExecutableForTest(w *throwaway.Workspace, copies *Copies, path string) error {
	if err := canonicalExecutable(path); err != nil {
		return err
	}
	if _, exists := copies.programs[path]; exists {
		return nil
	}
	copy, err := makeCopy(w.Path(), path)
	if err != nil {
		return err
	}
	copies.programs[path] = copy
	w.RecordPath(copy.path)
	return nil
}

// NewSourceForTest is deliberately absent from a released binary.
func NewSourceForTest(w *throwaway.Workspace, copies, controls *Copies, subject, computation Invocation, resolve func(observe.Key, observe.Spec) (Invocation, error), afterWait func(observe.Spec) error) *Source {
	product, err := unix.Sysctl("kern.osproductversion")
	if err != nil {
		panic(err)
	}
	build, err := unix.Sysctl("kern.osversion")
	if err != nil {
		panic(err)
	}
	return &Source{product: product, build: build, workspace: w, copies: copies, controlCopies: controls, subject: subject, computation: computation, resolve: resolve, afterWait: afterWait}
}

func SourceControlsForTest(s *Source) (observe.Run, ControlFacts, string, string) {
	return s.controlProbe, s.controlFacts, s.product, s.build
}
