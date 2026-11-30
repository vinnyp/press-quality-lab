//go:build !darwin

package confine

import (
	"fmt"

	"github.com/vinnyp/press-quality-lab/internal/observe"
)

type Copies struct{}

func NewCopies(_, _, _ string) (*Copies, error) {
	return nil, fmt.Errorf("QR1: confinement requires macOS")
}
func (*Copies) Start(Invocation) (Process, error) {
	return nil, fmt.Errorf("QR1: confinement requires macOS")
}

// Source keeps only its controls where the Darwin source cannot run.
type Source struct{ controls *observe.Controls }

func (s *Source) observe(observe.Key, observe.Spec) (observe.Run, error) {
	return observe.Run{}, refusal()
}
