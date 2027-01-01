package observe

// Key is QT5's invocation key. A source must not interpret it as a decision.
type Key = map[string]any

// Spec supplies the immutable planned context for one invocation.
type Spec struct {
	// HomeUnavailable records a failed identity-checked home preparation.
	HomeUnavailable     bool
	HomePath, HomeKind  string
	Canary, PlantedPath string
	PlantedBefore       FileFacts
	Before              HomeSnapshot
	CapturePaths        map[string]string
	// ExchangeReads contains only the named steps for a live computation.
	ExchangeReads   []Invocation
	NeedsCredential bool
	StoreControl    *bool
	// BudgetSeconds supplies this invocation's budget, including QD2's fixed
	// discovery budget and QA6's computation budget; zero uses planned context.
	BudgetSeconds int
	CheckID       string
	Preimage      map[string]any
}

// Controls are grade-wide facts.
type Controls struct {
	KnownFastWithin      bool
	ReadCalibrationMoved bool
	PrivateCopyUnchanged bool
}

// Invocation pairs raw facts with the key of a run that actually happened.
// An absent invocation is not a failed invocation.
type Invocation struct {
	Key Key
	Run Run
}

// Source supplies facts only. Errors denote engine faults, never observations.
// Observe is called only when sequencing reaches the invocation it serves.
type Source interface {
	Controls() (Controls, error)
	Observe(Key, Spec) (Run, error)
}
