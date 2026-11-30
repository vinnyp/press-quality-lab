package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// NewSource requires a Darwin host and an armed builder.
// A nil builder deliberately keeps this slice's real verifier unarmed.
func NewSource(p grade.Planned, host grade.Host, workspace *throwaway.Workspace, launcher string, builder grade.Builder) (observe.Source, error) {
	if host.OperatingSystem != "darwin" || builder == nil {
		return refusingSource{}, nil
	}
	return builder(p, host, workspace, launcher)
}

type refusingSource struct{}

func (s refusingSource) Controls() (observe.Controls, error) {
	return observe.Controls{}, nil
}
func (refusingSource) BeforeHome() error { return refusal() }
func (refusingSource) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	return observe.Run{}, refusal()
}
func refusal() error {
	return &grade.Error{Code: 70, Rule: "QO1", Cause: "real source must never observe without verified confinement"}
}

func controlsPermitObservation(c observe.Controls) bool {
	return c.SubjectVariant.Applied && c.ComputationVariant.Applied && c.ConfinementApplied && c.SelfTestPassed && c.PrivateCopyUnchanged
}

func (s *Source) BeforeHome() error {
	if s.controls == nil || !controlsPermitObservation(*s.controls) {
		return refusal()
	}
	return nil
}

func (s *Source) Observe(key observe.Key, spec observe.Spec) (observe.Run, error) {
	if err := s.BeforeHome(); err != nil {
		return observe.Run{}, err
	}
	return s.observe(key, spec)
}
