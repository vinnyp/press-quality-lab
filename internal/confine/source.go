package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// NewSource applies the exact supported-system gate before invoking a builder.
// A nil builder deliberately keeps this slice's real verifier unarmed.
func NewSource(p grade.Planned, host grade.Host, workspace *throwaway.Workspace, launcher string, builder grade.Builder) (observe.Source, error) {
	named := host.OperatingSystem == "darwin" && observe.SystemNamed(host.ProductVersion)
	if !named || builder == nil {
		return refusingSource{named: named}, nil
	}
	return builder(p, host, workspace, launcher)
}

type refusingSource struct{ named bool }

func (s refusingSource) Controls() (observe.Controls, error) {
	return observe.Controls{SystemNamed: s.named}, nil
}
func (refusingSource) BeforeHome() error { return refusal() }
func (refusingSource) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	return observe.Run{}, refusal()
}
func refusal() error {
	return &grade.Error{Code: 70, Rule: "QO1", Cause: "real source must never observe without verified confinement"}
}

func controlsPermitObservation(c observe.Controls) bool {
	return c.SystemNamed && c.ConfinementApplied && c.SelfTestPassed && c.PrivateCopyUnchanged
}
