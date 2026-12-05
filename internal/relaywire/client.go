package relaywire

import "encoding/json"

// RefusalContext is captured by the client at the invocation's first Open.
// TargetPrefix is the grade prefix and segment, never an upstream origin.
type RefusalContext struct {
	Key          json.RawMessage
	TargetPrefix string
}

// ClientFault ends a grade without COMPLETE. Running is captured at the fault,
// before teardown; completed barriers have already removed their invocations.
type ClientFault struct {
	Running []string
	Err     error
}

func (e *ClientFault) Error() string { return "relay_fault" }
func (e *ClientFault) Unwrap() error { return e.Err }

// RelayEnded identifies a transport/process end without importing wire types.
func (e *ClientFault) RelayEnded() bool { return true }

// ClientEnd distinguishes caller cancellation from a relay failure.
type ClientEnd struct{ Err error }

func (e *ClientEnd) Error() string { return "relay ended by caller" }
func (e *ClientEnd) Unwrap() error { return e.Err }

// InvocationFault completes a failed invocation barrier without ending the relay.
type InvocationFault struct{ Invocation, Cause string }

func (e *InvocationFault) Error() string { return "relay invocation fault: " + e.Cause }
