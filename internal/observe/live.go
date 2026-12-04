package observe

import "time"

// LiveTiming is the final measurement after an invocation's group has ended.
// Decisions require a budget/ceiling stop and compare elapsed time with the
// final extended deadline. A natural exit may be sampled after that deadline.
// Budget is the original, unextended invocation budget.
// The source excludes the engine's teardown interval.
type LiveTiming struct {
	Budget, Elapsed, Deadline, Ceiling           time.Duration
	CallsExceeded, RemoteFailed, KnownFastWithin bool
	// OverBudget and AtCeiling retain the source's stop measurement. Both are
	// false when it found the group already ended, even after a delayed sample.
	OverBudget, AtCeiling bool
}

// Exchange holds attributed exchange facts without a transport dependency.
// Class is an exchange class only. Refusal records have an empty Class and
// a non-empty Refusal; they are never answered or remote-failed exchanges.
// Position and Ordinal are one-based within the invocation and request chain.
type Exchange struct {
	Position, Ordinal         int
	Method, Path              string
	Query                     [][2]string
	RequestBody, ResponseBody []byte
	Status                    int
	Class                     string
	Refusal                   string
}

// LiveFacts accompanies a completed invocation; it is never confinement proof.
type LiveFacts struct {
	CouldNotStart bool
	Timing        LiveTiming
	Exchanges     []Exchange
}

// LiveInput contains invocation-specific inputs unavailable to offline sources.
// Credentials names the state to apply, never a value to record. Stimulus names
// the relay arm; Input carries a computation's sanitized exchange lines.
type LiveInput struct {
	Credentials string
	Stimulus    string
	Input       []byte
}

// LiveSource supplies completed live or replay invocations. The command owns
// construction and relay wiring, keeping collection independent of transports.
type LiveSource interface {
	Controls() (Controls, error)
	Invoke(Key, Spec, LiveInput) (Run, error)
}

// LiveEngineSignal reports a leader ending by a signal the engine sends.
// A group teardown can signal descendants after the leader already exited.
func LiveEngineSignal(e End) bool {
	return e.EngineKilled && (e.Signal == 9 || e.Signal == 15 || e.SignalName == "SIGKILL" || e.SignalName == "SIGTERM")
}
