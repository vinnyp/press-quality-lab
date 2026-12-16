package main

import "errors"

// Remove only the relay fault already recorded by the trial. Joined teardown
// failures still prevent publication, even when the relay also ended.
func steeringRelayCloseError(err, observed error) error {
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var kept []error
		for _, child := range joined.Unwrap() {
			kept = append(kept, steeringRelayCloseError(child, observed))
		}
		return errors.Join(kept...)
	}
	if observed != nil && errors.Is(err, observed) {
		if wrapped, ok := err.(interface{ Unwrap() error }); ok && errors.Is(wrapped.Unwrap(), observed) {
			return steeringRelayCloseError(wrapped.Unwrap(), observed)
		}
		return nil
	}
	return err
}
