package confine

import (
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"testing"
)

func TestOtherSystemGateControls(t *testing.T) {
	called := false
	source, err := NewSource(grade.Planned{}, grade.Host{OperatingSystem: "linux"}, nil, "", func(grade.Planned, grade.Host, *throwaway.Workspace, string) (observe.Source, error) {
		called = true
		return refusingSource{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	c, err := source.Controls()
	if err != nil {
		t.Fatal(err)
	}
	if called || c.GatePassed() {
		t.Fatalf("builder called=%t controls=%+v", called, c)
	}
}
func TestControlsGatePredicate(t *testing.T) {
	for _, subject := range []bool{false, true} {
		for _, computation := range []bool{false, true} {
			for _, self := range []bool{false, true} {
				c := observe.Controls{SubjectVariant: observe.VariantResult{Applied: subject}, ComputationVariant: observe.VariantResult{Applied: computation}, SelfTestPassed: self}
				// Independent literal bit table: only all three facts pass; aggregate and other controls do not enter the gate predicate.
				bits := 0
				if subject {
					bits += 4
				}
				if computation {
					bits += 2
				}
				if self {
					bits++
				}
				for _, aggregate := range []bool{false, true} {
					c.ConfinementApplied = aggregate
					if got := c.GatePassed(); got != (bits == 7) {
						t.Fatalf("bits=%d aggregate=%t passed=%t", bits, aggregate, got)
					}
				}
			}
		}
	}
}
