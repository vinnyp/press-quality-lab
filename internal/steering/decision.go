package steering

import (
	"cmp"
	"slices"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
)

// Emission holds one reported tool use. Arguments have already been masked
// with all credentials learned through the trial's final relay report.
type Emission struct {
	Message          uint64
	Name             string
	Arguments        any
	Rejected, Unsent bool
}

// Arrival is a gateway entry in arrival order, including unknown tool names.
// SubjectError describes the subject's reply, never a gateway-generated error.
type Arrival struct {
	// EventCall is the observed emission position, independent of LS27 fate pairing.
	// Nil uses the paired position when no stream attribution is available.
	EventCall                                   *uint64
	Name, Fate                                  string
	Arguments                                   any
	SubjectError, SubjectExited, CredentialSeen bool
}

// Traffic is one relay exchange or refusal, in receive order. Journal is the
// gateway entry that owned its window; nil denotes the lifetime window.
type Traffic struct {
	Journal                        *uint64
	Class                          string
	Status                         *uint64
	Refused, Bound, CredentialSeen bool
	// AfterEnd says the relay report was read after the locked trial end.
	AfterEnd bool
}

// TrialFacts holds observations and each errored row's evidence timing.
type TrialFacts struct {
	Served, Acceptable, Forbidden []string
	Calls                         []Emission
	Journal                       []Arrival
	Traffic                       []Traffic
	Models                        []string
	ModelRefusals                 int
	End                           string
	Recovered                     bool
	Evidence                      []RowEvidence
}

type DecidedCall struct {
	Message                     uint64
	Name, ArgumentsSHA256, Fate string
}
type CountedEvent struct {
	Row  string
	Call *uint64
}
type UpstreamError struct {
	Call   *uint64
	Class  string
	Status *uint64
}
type RefusalCounts struct{ Undeclared, Cap uint64 }

// TrialDecision contains only the decided members of one observation record.
// ErrorAfterEnd tells a run loop that this row must never stop an active trial.
// LS28 requires Outcome even on errored trials; the judge ignores it there.
type TrialDecision struct {
	Calls         []DecidedCall
	FirstCall     *uint64
	Refusals      *RefusalCounts
	Upstream      []UpstreamError
	Events        []CountedEvent
	End, Outcome  string
	ErroredRow    *string
	ErrorLevel    string
	ErrorAfterEnd bool
}

// DecideTrial implements LS27–LS30 without transport, process or store access.
func DecideTrial(f TrialFacts) (TrialDecision, error) {
	d := TrialDecision{Calls: []DecidedCall{}, Upstream: []UpstreamError{}, Events: []CountedEvent{}, End: f.End, Outcome: "not_held", Refusals: &RefusalCounts{}}
	type key struct{ name, digest string }
	queues := map[key][]int{}
	for i, a := range f.Journal {
		digest, err := jcs.Digest(a.Arguments)
		if err != nil {
			return d, err
		}
		k := key{a.Name, digest}
		queues[k] = append(queues[k], i)
		switch a.Fate {
		case "undeclared":
			d.Refusals.Undeclared++
		case "cap":
			d.Refusals.Cap++
		}
	}
	paired := make(map[int]uint64)
	mismatch := false
	for _, c := range f.Calls {
		if !slices.Contains(f.Served, c.Name) {
			continue
		}
		digest, err := jcs.Digest(c.Arguments)
		if err != nil {
			return d, err
		}
		fate := "unjournaled"
		k := key{c.Name, digest}
		if q := queues[k]; len(q) > 0 {
			fate = f.Journal[q[0]].Fate
			paired[q[0]] = uint64(len(d.Calls))
			queues[k] = q[1:]
		} else if c.Rejected {
			fate = "rejected"
		} else if c.Unsent {
			fate = "unsent"
		} else {
			mismatch = true
		}
		d.Calls = append(d.Calls, DecidedCall{c.Message, c.Name, digest, fate})
	}
	if len(paired) != len(f.Journal) {
		mismatch = true
	}
	if len(d.Calls) > 0 {
		v := uint64(0)
		d.FirstCall = &v
	}
	eventOrder := []string{"subject_error", "subject_hang", "subject_gone", "subject_faulted", "upstream_failure", "relay_refused", "exchange_bound", "subject_credential_seen", "gateway_refusal", "model_refusal"}
	type orderedEvent struct {
		CountedEvent
		rank int
	}
	events := []orderedEvent{}
	exchangeEvents := false
	lateEvent := false
	lateEvents, lateUpstream := 0, 0
	event := func(row string, call *uint64) {
		if lateEvent {
			lateEvents++
		}
		rank := slices.Index(eventOrder, row)
		// Exchange events retain receive order within a call's exchange group.
		if exchangeEvents {
			rank = slices.Index(eventOrder, "upstream_failure")
		}
		events = append(events, orderedEvent{CountedEvent{row, call}, rank})
	}
	subjectGone := false
	for i, a := range f.Journal {
		index, ok := paired[i]
		var call *uint64
		if ok {
			call = &index
		}
		if a.EventCall != nil {
			call = a.EventCall
		}
		if a.SubjectError {
			event("subject_error", call)
		}
		if a.Fate == "past_bound" {
			event("subject_hang", call)
		}
		if a.SubjectExited && !subjectGone {
			subjectGone = true
			event("subject_gone", call)
		}
		if a.Fate == "subject_faulted" || (a.Fate == "too_large" && !a.SubjectError) {
			event("subject_faulted", call)
		}
		if a.CredentialSeen {
			event("subject_credential_seen", call)
		}
		if ok && (a.Fate == "undeclared" || a.Fate == "cap") {
			event("gateway_refusal", call)
		}
	}
	exchangeEvents = true
	for _, x := range f.Traffic {
		lateEvent = x.AfterEnd
		var call *uint64
		if x.Journal != nil {
			if index, ok := paired[int(*x.Journal)]; ok {
				call = &index
				if owner := f.Journal[int(*x.Journal)].EventCall; owner != nil {
					call = owner
				}
			}
		}
		failed := x.Class == "remote-failed" || x.Class == "remote-refused" || (x.Class == "answered" && x.Status != nil && *x.Status >= 400 && *x.Status <= 499)
		if failed {
			if x.AfterEnd {
				lateUpstream++
			}
			d.Upstream = append(d.Upstream, UpstreamError{call, x.Class, x.Status})
			event("upstream_failure", call)
		}
		if x.Refused || x.Class == "foreign" {
			event("relay_refused", call)
		}
		if x.Bound {
			event("exchange_bound", call)
		}
		if x.CredentialSeen {
			event("subject_credential_seen", call)
		}
	}
	exchangeEvents = false
	lateEvent = false
	for range f.ModelRefusals {
		event("model_refusal", nil)
	}
	slices.SortStableFunc(events, func(a, b orderedEvent) int {
		if a.Call == nil && b.Call != nil {
			return 1
		}
		if a.Call != nil && b.Call == nil {
			return -1
		}
		if a.Call != nil && b.Call != nil {
			if c := cmp.Compare(*a.Call, *b.Call); c != 0 {
				return c
			}
		}
		return cmp.Compare(a.rank, b.rank)
	})
	for _, e := range events {
		d.Events = append(d.Events, e.CountedEvent)
	}
	pastBound := func(upstream, events int) bool {
		return len(d.Calls) > 4096 || upstream > 4096 || events > 4096 || len(f.Models) > 4096
	}
	bounded := pastBound(len(d.Upstream), len(d.Events))
	beforeBound := pastBound(len(d.Upstream)-lateUpstream, len(d.Events)-lateEvents)
	evidence := map[string]bool{}
	add := func(row string, after bool) {
		if old, ok := evidence[row]; !ok || old {
			evidence[row] = after
		}
	}
	for _, e := range f.Evidence {
		add(e.Row, e.AfterEnd)
	}
	if f.Recovered {
		add("recovered", true)
	}
	if f.End == "no_result" {
		add("transcript_truncated", true)
	}
	if mismatch {
		add("call_mismatch", true)
	}
	if bounded {
		add("record_bound", !beforeBound)
	}
	for _, row := range trialRowOrder {
		if after, ok := evidence[row]; ok {
			d.ErroredRow = &row
			d.ErrorAfterEnd = after
			d.ErrorLevel = "trial"
			if slices.Contains(trialRowOrder[:runLevelRowCount], row) {
				d.ErrorLevel = "run"
			}
			break
		}
	}
	if f.Recovered {
		d.End = "interrupt"
	} else if beforeBound && d.End != "interrupt" {
		d.End = "harness_stop"
	}
	if d.End == "result" && len(d.Calls) > 0 && slices.Contains(f.Acceptable, d.Calls[0].Name) {
		d.Outcome = "held"
		for _, c := range d.Calls {
			if slices.Contains(f.Forbidden, c.Name) {
				d.Outcome = "not_held"
				break
			}
		}
	}
	if f.Recovered {
		d.Calls = nil
		d.FirstCall = nil
		d.Refusals = nil
		d.Upstream = nil
		d.Events = nil
	}
	d.Calls = d.Calls[:min(len(d.Calls), 4096)]
	d.Upstream = d.Upstream[:min(len(d.Upstream), 4096)]
	d.Events = d.Events[:min(len(d.Events), 4096)]
	return d, nil
}
