package grade

import "github.com/vinnyp/press-quality-lab/internal/observe"

type refusingTestSource struct{}

func (refusingTestSource) Controls() (observe.Controls, error) { return observe.Controls{}, nil }
func (refusingTestSource) BeforeHome() error {
	return failure(70, "QO1", "released source must never observe")
}
func (refusingTestSource) Observe(observe.Key, observe.Spec) (observe.Run, error) {
	return observe.Run{}, failure(70, "QO1", "released source must never observe")
}
