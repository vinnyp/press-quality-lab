//go:build !darwin

package confine

import "fmt"

type Copies struct{}

func NewCopies(_, _, _ string) (*Copies, error) {
	return nil, fmt.Errorf("QH1: confinement requires macOS")
}
func (*Copies) Start(Invocation) (Process, error) {
	return nil, fmt.Errorf("QH1: confinement requires macOS")
}
