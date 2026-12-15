package livecapture

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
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
	Masker *livemask.Masker
	// DisableSetBound is used when no recording was requested.
	DisableSetBound bool
	// SteeringTransient admits steering-only refusal facts.
	SteeringTransient bool
	// SetLimit is the caller's recording bound; zero uses QL32.
	SetLimit                      uint64
	Request, Response             livemask.HeaderPolicy
	QueryLocations, ResponseParts []string
	LeakMasker                    *livemask.Masker
	Locations                     func(invocation, field string, text string) []livemask.ValueSpan
	PlaceCredentials              func(string, map[string]string)
	Playback                      func(*relaywire.Match) (*relaywire.Playback, error)
}

// RelayDecisionInputs are facts, not check outcomes. Collect/decide applies
// QL42's precedence and requiredness; the judge alone decides verdicts.
type RelayDecisionInputs struct {
	// The learned-value end has its own cause, even through ClientFault.
	LearnedBound bool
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
	arrival                 int
	classCounts, ruleCounts map[string]uint64
	mu                      sync.Mutex
	config                  RelayStoreConfig
	observed                []relaywire.Frame
	exchanges               []*relaywire.Exchange
	refusals                []relayStoredRefusal
	contexts                map[string]RelayRefusalContext
	targetPrefixes          map[string][]string
	pending                 map[string]bool
	starts                  map[relayKey]int
	inputs                  RelayDecisionInputs
	writingSet              bool
	receivedBytes           uint64
	refusalCount            uint64
	pendingRefusals         map[*relaywire.Refusal]relayStoredRefusal
	exchangeCount           uint64
	refusalsNotKept         uint64
	requestLeak, scanBound  bool
	finalized               bool
	learnedBound            bool
	transientUnconfirmed    bool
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
	config.Masker.LimitLearned(4096, 256<<10)
	return &RelayStore{classCounts: map[string]uint64{}, ruleCounts: map[string]uint64{}, config: config, contexts: map[string]RelayRefusalContext{}, pending: map[string]bool{}, starts: map[relayKey]int{}, inputs: RelayDecisionInputs{Complete: true, InvocationFaults: map[string][]string{}, ExchangeBounds: map[string]bool{}}}, nil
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
	s.syncLearnedBound()
	if s.learnedBound {
		return &LearnedBoundEnd{}
	}
	if err := s.learn(copy); err != nil {
		return err
	}
	if f, ok := frame.(*relaywire.Exchange); ok {
		seen, err := s.responseCredentialSeen(f)
		if err != nil {
			return err
		}
		f.CredentialSeen = seen
	}
	s.syncLearnedBound()
	if s.learnedBound {
		if f, ok := copy.(*relaywire.Exchange); ok {
			var attr map[string]json.RawMessage
			if err := json.Unmarshal(f.Attribution, &attr); err != nil {
				return err
			}
			if attr == nil {
				attr = map[string]json.RawMessage{}
			}
			attr["closed"], attr["cause"] = json.RawMessage(`"bound"`), json.RawMessage(`"recording_bound"`)
			f.Attribution, err = json.Marshal(attr)
			if err != nil {
				return err
			}
		}
	}
	arrival := s.arrival
	s.arrival++
	s.scanFrame(copy)
	if f, ok := copy.(*relaywire.Refusal); ok {
		// Refusal records contain only a byte count, never body bytes. Keep that
		// count separately while dropping the scanned wire body immediately.
		var record map[string]json.RawMessage
		if err := json.Unmarshal(f.Record, &record); err != nil {
			return err
		}
		var request map[string]json.RawMessage
		if data := record["request"]; len(data) > 0 && string(data) != "null" {
			if err := json.Unmarshal(data, &request); err != nil {
				return err
			}
			var body []byte
			if data, ok := request["body"]; ok {
				if err := json.Unmarshal(data, &body); err != nil {
					return err
				}
			} else if _, err := relaywire.ParseRefusalFacts(f); err != nil {
				return err
			}
			record["scanned_body_bytes"], err = json.Marshal(len(body))
			if err != nil {
				return err
			}
			request["body"] = json.RawMessage(`null`)
			record["request"], err = json.Marshal(request)
			if err != nil {
				return err
			}
			f.Record, err = json.Marshal(record)
			if err != nil {
				return err
			}
		}
		if s.pendingRefusals == nil {
			s.pendingRefusals = map[*relaywire.Refusal]relayStoredRefusal{}
		}
		original, ok := frame.(*relaywire.Refusal)
		if !ok {
			return fmt.Errorf("refusal clone type mismatch")
		}
		s.pendingRefusals[original] = relayStoredRefusal{frame: f, arrival: arrival}
		if len(s.refusals) < 1000 {
			s.observed = append(s.observed, copy)
		}
	} else if _, ok := copy.(*relaywire.Exchange); !ok {
		s.observed = append(s.observed, copy)
	}
	switch f := copy.(type) {
	case *relaywire.ExchangeOpen:
		if !f.Own {
			s.starts[relayKey{invocation: f.Invocation, position: f.Position}] = arrival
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
		s.exchangeCount++
		s.classCounts[f.Class]++
		var attr relayStoreAttribution
		if err := json.Unmarshal(f.Attribution, &attr); err != nil {
			return err
		}
		if attr.Closed == "bound" || attr.Cause == "exchange_bound" {
			s.inputs.ExchangeBounds[f.Invocation] = true
		}
		if attr.Cause == "recording_bound" && !s.learnedBound {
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
		if s.config.DisableSetBound {
			s.transientUnconfirmed = s.transientUnconfirmed || plan.attr.MaskingUnconfirmed
			if err := s.confirmTransient(plan); err != nil {
				return err
			}
			delete(s.starts, relayKey{invocation: f.Invocation, position: f.Position})
			break
		}
		line, err := plan.line(livemask.Result{})
		if err != nil {
			return err
		}
		s.addBytes(uint64(len(line)))
		if !s.inputs.RecordingBound || s.learnedBound {
			s.exchanges = append(s.exchanges, f)
			s.observed = append(s.observed, f)
		}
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
	if previous, exists := s.contexts[id]; exists {
		context.Key = previous.Key
	}
	s.contexts[id] = context
	if s.targetPrefixes == nil {
		s.targetPrefixes = map[string][]string{}
	}
	prefixes := s.targetPrefixes[id]
	if context.TargetPrefix != "" && !slices.Contains(prefixes, context.TargetPrefix) {
		s.targetPrefixes[id] = append(prefixes, context.TargetPrefix)
	}
	s.pending[id] = true
	return nil
}

// InvocationPath removes only a segment registered for this invocation. Earlier
// launches stay registered after a relaunch so their late traffic stays relative.
func (s *RelayStore) InvocationPath(id, path string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, prefix := range s.targetPrefixes[id] {
		if path == prefix || strings.HasPrefix(path, prefix+"/") {
			return strings.TrimPrefix(path, prefix)
		}
	}
	return path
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
	var learned *LearnedBoundEnd
	switch {
	case errors.As(err, &learned):
		s.syncLearnedBound()
		s.learnedBound = true
		s.inputs.LearnedBound, s.inputs.RecordingBound, s.inputs.Complete = true, true, false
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

// setLimit is the caller's recording bound, or QL32's 1 GiB.
func (s *RelayStore) setLimit() uint64 {
	if s.config.SetLimit != 0 {
		return s.config.SetLimit
	}
	return relaySetLimit
}

// enforcingSet reports whether a set is being written: a recording was
// requested and a set file has been accounted.
func (s *RelayStore) enforcingSet() bool { return !s.config.DisableSetBound && s.writingSet }

// AccountFile counts facts/outcomes and any other set-file bytes U13 supplies.
// COMPLETE and refusals.jsonl are excluded; all other files count (QL32).
// Calling AccountFile starts set-size enforcement; U12 never writes a set.
func (s *RelayStore) AccountFile(n uint64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.writingSet = true
	s.addBytes(n)
}
func (s *RelayStore) addBytes(n uint64) {
	limit := s.setLimit()
	if s.enforcingSet() && (n >= limit || s.receivedBytes >= limit-n) {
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
	s.mu.Lock()
	defer s.mu.Unlock()
	pending, ok := s.pendingRefusals[frame]
	reduced := pending.frame
	if !ok || reduced == nil {
		return fmt.Errorf("refusal must be observed before recording")
	}
	facts, err := relaywire.ParseRefusalFacts(reduced)
	if err != nil {
		return err
	}
	var wire struct{ Request *struct{ Target string } }
	if err := json.Unmarshal(reduced.Record, &wire); err != nil {
		return err
	}
	if wire.Request != nil {
		for _, prefix := range s.targetPrefixes[facts.Invocation] {
			if relayRelativeTarget(wire.Request.Target, prefix) != nil {
				context.TargetPrefix = prefix
				break
			}
		}
	}
	if err := validateRefusalFacts(facts, context, s.config.SteeringTransient); err != nil {
		return err
	}
	if s.finalized {
		return fmt.Errorf("relay store already finalized")
	}
	defer delete(s.pendingRefusals, frame)
	s.refusalCount++
	s.ruleCounts[facts.Rule]++
	if len(s.refusals) >= 1000 {
		s.refusalsNotKept++
		return nil
	}
	// Observe has scanned and reduced this record; it owns the retained copy.
	kept := reduced
	// Even a refusal with its request omitted must fit the line limit before
	// it occupies one of the first 1000 kept slots. Its key is never masked.
	if facts.Invocation != "" && len(context.Key) > 60000 {
		minimum := relayRefusalRecord{Part: "refusal", Key: context.Key, Rule: facts.Rule, Incomplete: facts.Incomplete}
		if !facts.Incomplete && facts.Status != 0 {
			minimum.Status = &facts.Status
		}
		line, err := marshalRelayRecord(minimum)
		if err != nil {
			return err
		}
		if len(line)+1 > 65536 {
			for i, f := range s.observed {
				if f == kept {
					s.observed = append(s.observed[:i], s.observed[i+1:]...)
					break
				}
			}
			s.refusalsNotKept++
			return nil
		}
	}
	context.Key = bytes.Clone(context.Key)
	s.refusals = append(s.refusals, relayStoredRefusal{kept, context, pending.arrival})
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
	s.syncLearnedBound()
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
	if f, ok := frame.(*relaywire.Refusal); ok && f != nil {
		return &relaywire.Refusal{Record: bytes.Clone(f.Record)}, nil
	}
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
		return s.config.Masker.Live(relaywire.StripQueries(cause))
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
	s.exchanges = nil
	kept := s.observed[:0]
	for _, frame := range s.observed {
		if _, ok := frame.(*relaywire.Exchange); !ok {
			kept = append(kept, frame)
		}
	}
	clear(s.observed[len(kept):])
	s.observed = kept
	s.inputs.RecordingBound = true
	s.inputs.Complete = false
}

// No recording is requested: confirm each body now, then release its frame.
func (s *RelayStore) confirmTransient(plan *relayExchangePlan) error {
	request, response := plan.request, plan.response
	confirm := func(text string) {
		s.transientUnconfirmed = s.config.Masker.ConfirmText(text) || s.transientUnconfirmed
	}
	// QL23 applies to methods too, including configured capital-letter shapes.
	confirm(request.Method)
	confirm(request.Target)
	if !plan.cut {
		confirm(string(request.Body))
	}
	for name, values := range request.Headers {
		confirm(name)
		for _, value := range values {
			confirm(value)
		}
	}
	if response != nil {
		if !plan.cut {
			confirm(string(response.Body))
		}
		for name, values := range response.Headers {
			confirm(name)
			for _, value := range values {
				confirm(value)
			}
		}
	}
	return nil
}
