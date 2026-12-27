package observe

import (
	"time"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

// LiveTiming is the final measurement after an invocation's group has ended.
// Decisions require a budget/ceiling stop and compare elapsed time with the
// final extended deadline. A natural exit may be sampled after that deadline.
// Budget is the original, unextended invocation budget.
// The source excludes the engine's teardown interval.
type LiveTiming struct {
	Budget, Elapsed, Deadline, Ceiling           time.Duration
	CallsExceeded, RemoteFailed, KnownFastWithin bool
	// Extended reports a positive extension before the ceiling caps it.
	Extended bool
	// OverBudget and AtCeiling retain the source's stop measurement. Both are
	// false when it found the group already ended, even after a delayed sample.
	OverBudget, AtCeiling bool
}

// Exchange holds attributed exchange facts without a transport dependency.
// Class is an exchange class only. Refusal records have an empty Class and
// a non-empty Refusal; they are never answered or remote-failed exchanges.
// Position and Ordinal are one-based within the invocation and request chain.
type Exchange struct {
	// TransportCause is an unwrapped diagnostic, used only on the scorecard.
	TransportCause            string
	Canary                    bool
	Started, Ended            time.Duration
	EndKnown                  bool
	Location                  string
	OriginalLocation          string
	Credentials               []byte
	Position, Ordinal         int
	Method, Path              string
	Query                     [][2]string
	RequestBody, ResponseBody []byte
	Status                    int
	Closed                    string
	Class                     string
	Cause                     string
	Refusal                   string
}

// RequestTextPolicy prepares a request component with replay canaries.
type RequestTextPolicy interface {
	ReplayRequestText(livemask.RequestText) string
}

// LiveFacts accompanies a completed invocation; it is never confinement proof.
type LiveFacts struct {
	// RequestMasker is replay matching's placed-canary policy; nil in live.
	RequestMasker RequestTextPolicy
	PerGrade      []string
	LeakTexts     []LeakText
	// CanaryFirst is the first forwarded Basic canary exchange of the grade.
	// Later Basic canary arms are served from that exchange, without forwarding.
	CanaryFirst    *Exchange
	Unattributed   bool
	MCP            *MCPFacts
	BaseURL        string
	CouldNotStart  bool
	RelayFault     bool
	RecordingBound bool
	ExchangeBound  bool
	Timing         LiveTiming
	Exchanges      []Exchange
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

// LiveEngineEnded reports an engine stop using the final budget measurement.
// Descendant cleanup after a natural exit alone does not end the invocation.
func LiveEngineEnded(e End, t LiveTiming) bool {
	return e.EngineKilled && (t.OverBudget || t.AtCeiling)
}
