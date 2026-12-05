package livecapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

const relaySetLimit uint64 = 1 << 30

// RelayStoreConfig supplies grade-owned masking and scan policies. Masker must
// be fresh for this store. LeakMasker contains only placed secret values of at
// least eight bytes (QL47); it is separate from QL23's broader masked-value set.
// Locations returns all declared locations for those secrets in one request
// text (target, header name/value, or body), including shared locations.
// Playback is only needed by a replay caller.
type RelayStoreConfig struct {
	Masker                        *livemask.Masker
	Request, Response             livemask.HeaderPolicy
	QueryLocations, ResponseParts []string
	LeakMasker                    *livemask.Masker
	Locations                     func(invocation, field string, text string) []livemask.ValueSpan
	Playback                      func(*relaywire.Match) (*relaywire.Playback, error)
}

// RelayDecisionInputs are facts, not check outcomes. Collect/decide applies
// QL42's precedence and requiredness; the judge alone decides verdicts.
type RelayDecisionInputs struct {
	// QL36: a transport/process end affects running and all undecided checks.
	RelayFault   bool
	RunningAtEnd []string
	// QL28: cancellation is a caller end, not a relay fault.
	CallerEnd bool
	// QL36: any fault affects key-leak, including one between invocations.
	AnyRelayFault bool
	// QL36 and the close-ack row: faults remain scoped until acknowledgement.
	InvocationFaults map[string][]string
	// Unscoped faults carry the invocations pending at the instant observed.
	UnscopedFaults []RelayTimedFault
	// QL32: reached during collection, without ending the grade.
	RecordingBound            bool
	RecordingBoundInvocations []string
	ExchangeBounds            map[string]bool
	// QL54: a non-ending relay fault is still an engine fault.
	Complete bool
}

type RelayTimedFault struct {
	Cause       string
	Invocations []string
}

// RelayStore owns the in-memory half of live collection. It is separate from the
// launcher package so collection does not expand the current command's build
// dependencies. U13's recording package owns disk publication.
// No method starts a relay, writes a file, or decides a verdict.
type RelayStore struct {
	mu            sync.Mutex
	config        RelayStoreConfig
	observed      []relaywire.Frame
	exchanges     []*relaywire.Exchange
	refusals      []relayStoredRefusal
	contexts      map[string]RelayRefusalContext
	pending       map[string]bool
	starts        map[relayKey]int
	inputs        RelayDecisionInputs
	receivedBytes uint64
	refusalCount  uint64
	finalized     bool
}

type relayStoredRefusal struct {
	frame   *relaywire.Refusal
	context RelayRefusalContext
	arrival int
}

func NewRelayStore(config RelayStoreConfig) (*RelayStore, error) {
	if config.Masker == nil {
		return nil, fmt.Errorf("relay store requires a masker")
	}
	return &RelayStore{config: config, contexts: map[string]RelayRefusalContext{}, pending: map[string]bool{}, starts: map[relayKey]int{}, inputs: RelayDecisionInputs{Complete: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}}, nil
}

func (s *RelayStore) Observe(frame relaywire.Frame) error {
	copy, err := cloneRelayFrame(frame)
	if err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finalized {
		return fmt.Errorf("relay store already finalized")
	}
	if err := s.learn(copy); err != nil {
		return err
	}
	s.observed = append(s.observed, copy)
	switch f := copy.(type) {
	case *relaywire.ExchangeOpen:
		if !f.Own {
			s.starts[relayKey{invocation: f.Invocation, position: f.Position}] = len(s.observed) - 1
		}
	case *relaywire.Closed:
		if f.Error != "" {
			s.fault(f.Invocation, f.Error)
		}
		delete(s.pending, f.Invocation)
	case *relaywire.Fault:
		switch f.Cause {
		case "recording_bound":
			s.recordingBound()
			s.inputs.Complete = false
		case "exchange_bound":
			s.inputs.ExchangeBounds[f.Invocation] = true
		default:
			s.fault(f.Invocation, f.Cause)
		}
	case *relaywire.Exchange:
		s.exchanges = append(s.exchanges, f)
		var attr relayStoreAttribution
		if err := json.Unmarshal(f.Attribution, &attr); err != nil {
			return err
		}
		if attr.Closed == "bound" || attr.Cause == "exchange_bound" {
			s.inputs.ExchangeBounds[f.Invocation] = true
		}
		if attr.Cause == "recording_bound" {
			s.recordingBound()
		}
		// Count the schema representation, not base64 wire envelopes. Refusals
		// have their own budget and never enter this total (QL32).
		plan, err := planRelayExchange(f, s.contexts[f.Invocation], s.config, nil)
		if err != nil {
			return err
		}
		if plan.cut {
			s.inputs.ExchangeBounds[f.Invocation] = true
		}
		line, err := plan.line(livemask.Result{})
		if err != nil {
			return err
		}
		s.addBytes(uint64(len(line)))
	}
	return nil
}

// OpenInvocation is called when collection opens an invocation. It is also
// needed for invocations with no exchanges, and stays pending past process end
// until Observe receives Closed (QL29, QL36).
func (s *RelayStore) OpenInvocation(id string, context RelayRefusalContext) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finalized {
		return fmt.Errorf("relay store already finalized")
	}
	context.Key = bytes.Clone(context.Key)
	if _, exists := s.contexts[id]; !exists {
		s.contexts[id] = context
	}
	s.pending[id] = true
	return nil
}

func (s *RelayStore) fault(id, cause string) {
	s.inputs.AnyRelayFault = true
	s.inputs.Complete = false
	if id != "" {
		if s.pending[id] {
			s.inputs.InvocationFaults[id] = append(s.inputs.InvocationFaults[id], cause)
		}
		return
	}
	s.inputs.UnscopedFaults = append(s.inputs.UnscopedFaults, RelayTimedFault{Cause: cause, Invocations: s.pendingIDs()})
}
func (s *RelayStore) pendingIDs() []string {
	ids := make([]string, 0, len(s.pending))
	for id := range s.pending {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// End maps client error types without treating an ordinary invocation fault as
// a grade end. The caller feeds Stop/Err's result here after client teardown.
func (s *RelayStore) End(err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	var fault *RelayFault
	var end *RelayEnd
	var invocation *RelayInvocationFault
	switch {
	case errors.As(err, &fault):
		s.inputs.RelayFault, s.inputs.AnyRelayFault, s.inputs.Complete = true, true, false
		s.inputs.RunningAtEnd = append([]string(nil), fault.Running...)
	case errors.As(err, &end):
		s.inputs.CallerEnd, s.inputs.Complete = true, false
	case errors.As(err, &invocation):
		s.fault(invocation.Invocation, invocation.Cause)
	case err != nil:
		s.inputs.Complete = false
	}
}

// AccountFile counts facts/outcomes and any other set-file bytes U13 supplies.
// COMPLETE and refusals.jsonl are excluded; all other files count (QL32).
func (s *RelayStore) AccountFile(n uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.addBytes(n)
}
func (s *RelayStore) addBytes(n uint64) {
	if n >= relaySetLimit || s.receivedBytes >= relaySetLimit-n {
		s.recordingBound()
	}
	if ^uint64(0)-s.receivedBytes < n {
		s.receivedBytes = ^uint64(0)
	} else {
		s.receivedBytes += n
	}
	if s.inputs.RecordingBound {
		s.inputs.Complete = false
	}
}
func (s *RelayStore) Refusal(frame *relaywire.Refusal, context RelayRefusalContext) error {
	if frame == nil {
		return fmt.Errorf("nil relay refusal")
	}
	facts, err := refusalFacts(frame)
	if err != nil {
		return err
	}
	if err := validateRefusalFacts(facts, context); err != nil {
		return err
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.finalized {
		return fmt.Errorf("relay store already finalized")
	}
	s.refusalCount++
	context.Key = bytes.Clone(context.Key)
	s.refusals = append(s.refusals, relayStoredRefusal{&relaywire.Refusal{Record: bytes.Clone(frame.Record)}, context, len(s.observed) - 1})
	return nil
}
func (s *RelayStore) Match(match *relaywire.Match) (*relaywire.Playback, error) {
	if s.config.Playback == nil {
		return nil, fmt.Errorf("live store cannot supply playback")
	}
	return s.config.Playback(match)
}

// Inputs returns an independent snapshot for collect/decide.
func (s *RelayStore) Inputs() RelayDecisionInputs {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.maskedInputs()
}
func cloneRelayInputs(in RelayDecisionInputs) RelayDecisionInputs {
	out := in
	out.RecordingBoundInvocations = append([]string(nil), in.RecordingBoundInvocations...)
	out.RunningAtEnd = append([]string(nil), in.RunningAtEnd...)
	out.InvocationFaults = map[string][]string{}
	for id, causes := range in.InvocationFaults {
		out.InvocationFaults[id] = append([]string(nil), causes...)
	}
	out.ExchangeBounds = map[string]bool{}
	for id, bound := range in.ExchangeBounds {
		out.ExchangeBounds[id] = bound
	}
	if in.UnscopedFaults != nil {
		out.UnscopedFaults = make([]RelayTimedFault, len(in.UnscopedFaults))
	}
	for i, f := range in.UnscopedFaults {
		out.UnscopedFaults[i] = RelayTimedFault{f.Cause, append([]string(nil), f.Invocations...)}
	}
	return out
}

func cloneRelayFrame(frame relaywire.Frame) (relaywire.Frame, error) {
	var copy relaywire.Frame
	switch f := frame.(type) {
	case *relaywire.Exchange:
		if f != nil {
			copy = &relaywire.Exchange{}
		}
	case *relaywire.Refusal:
		if f != nil {
			copy = &relaywire.Refusal{}
		}
	case *relaywire.Fault:
		if f != nil {
			copy = &relaywire.Fault{}
		}
	case *relaywire.ExchangeOpen:
		if f != nil {
			copy = &relaywire.ExchangeOpen{}
		}
	case *relaywire.ExchangeClose:
		if f != nil {
			copy = &relaywire.ExchangeClose{}
		}
	case *relaywire.Closed:
		if f != nil {
			copy = &relaywire.Closed{}
		}
	case *relaywire.EngineResult:
		if f != nil {
			copy = &relaywire.EngineResult{}
		}
	case *relaywire.Match:
		if f != nil {
			copy = &relaywire.Match{}
		}
	case *relaywire.Final:
		if f != nil {
			copy = &relaywire.Final{}
		}
	default:
		return nil, fmt.Errorf("unsupported observed frame %T", frame)
	}
	if copy == nil {
		return nil, fmt.Errorf("nil observed frame %T", frame)
	}
	b, err := json.Marshal(frame)
	if err != nil {
		return nil, err
	}
	err = json.Unmarshal(b, copy)
	return copy, err
}

// maskedInputs re-masks raw causes after late response values have been learned.
func (s *RelayStore) maskedInputs() RelayDecisionInputs {
	out := cloneRelayInputs(s.inputs)
	mask := func(cause string) string {
		var b strings.Builder
		for i := 0; i < len(cause); {
			if cause[i] == '?' {
				for i < len(cause) && !strings.ContainsRune(" \t\r\n", rune(cause[i])) {
					i++
				}
				continue
			}
			b.WriteByte(cause[i])
			i++
		}
		return s.config.Masker.Live(b.String())
	}
	for id, causes := range out.InvocationFaults {
		for i, cause := range causes {
			out.InvocationFaults[id][i] = mask(cause)
		}
	}
	for i := range out.UnscopedFaults {
		out.UnscopedFaults[i].Cause = mask(out.UnscopedFaults[i].Cause)
	}
	return out
}

func (s *RelayStore) recordingBound() {
	if !s.inputs.RecordingBound {
		s.inputs.RecordingBoundInvocations = s.pendingIDs()
	}
	s.inputs.RecordingBound = true
	s.inputs.Complete = false
}
