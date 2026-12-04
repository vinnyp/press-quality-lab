package unconfined

import (
	"fmt"
	"sort"
	"time"
)

// Interval offsets use the engine's monotonic invocation clock. A nil end is
// outstanding through the instant sampled. U12 translates its ready clock.
type Interval struct {
	Start time.Duration
	End   *time.Duration
}
type Delay struct{ Start, Duration time.Duration }

// RelayFacts is a snapshot. A request is outstanding from its start, even
// before its exchange completes; U12 must report it in every such snapshot.
type RelayFacts struct {
	Outstanding, Own []Interval
	// RetryAfter is indexed by forwarded call, first at index 0. A call with
	// no delay keeps a zero-duration slot, so later calls retain their indices.
	RetryAfter []Delay
	// InjectedRetryAfter contains the injected fault's delay, if any.
	InjectedRetryAfter *Delay
	Calls              int
	RemoteFailed       bool
}

// Intervals is owned here so the future relay can supply facts without coupling.
type Intervals interface{ Snapshot() (RelayFacts, error) }

// Timing contains measured facts only; the decision layer applies QL38.
type Timing struct {
	Elapsed, Deadline, Ceiling           time.Duration
	OverBudget, AtCeiling, CallsExceeded bool
	RemoteFailed, KnownFastWithin        bool
}

type Budget struct {
	Duration time.Duration
	MaxCalls int
	Pacing   time.Duration
}

func union(intervals []Interval, now time.Duration) (time.Duration, error) {
	type span struct{ a, b time.Duration }
	spans := make([]span, 0, len(intervals))
	for _, i := range intervals {
		end := now
		if i.End != nil {
			end = *i.End
		}
		if i.Start < 0 || (i.End != nil && end < i.Start) {
			return 0, fmt.Errorf("invalid relay interval")
		}
		if i.Start >= now {
			continue
		}
		end = min(end, now)
		if i.Start < end {
			spans = append(spans, span{i.Start, end})
		}
	}
	sort.Slice(spans, func(i, j int) bool { return spans[i].a < spans[j].a })
	var total, end time.Duration
	for _, s := range spans {
		if s.b > end {
			total += s.b - max(s.a, end)
			end = s.b
		}
	}
	return total, nil
}

// Measure clips intervals to elapsed time, caps each delay, and keeps relay
// time separate from the outstanding/delay union as QL38 specifies.
func (b Budget) Measure(elapsed time.Duration, f RelayFacts, fast bool) (Timing, error) {
	t := Timing{Elapsed: elapsed, KnownFastWithin: fast, RemoteFailed: f.RemoteFailed, CallsExceeded: f.Calls > b.MaxCalls}
	if b.Duration <= 0 || b.Duration > 3600*time.Second || b.MaxCalls < 0 || b.MaxCalls > 65536 || b.Pacing < 0 || b.Pacing > time.Minute || elapsed < 0 {
		return t, fmt.Errorf("invalid invocation budget")
	}
	intervals := append([]Interval(nil), f.Outstanding...)
	var delays time.Duration
	delaysDue := append([]Delay(nil), f.RetryAfter...)
	if f.InjectedRetryAfter != nil {
		delaysDue = append(delaysDue, *f.InjectedRetryAfter)
	}
	for index, d := range delaysDue {
		if d.Start < 0 || d.Duration < 0 {
			return t, fmt.Errorf("invalid retry delay")
		}
		if d.Start > elapsed {
			continue
		}
		duration := min(d.Duration, time.Minute)
		// The ordered delays represent at most one exchange per call, plus
		// the injected fault. Excess calls cannot move the ceiling.
		if index < b.MaxCalls || index == len(f.RetryAfter) && f.InjectedRetryAfter != nil {
			delays += duration
		}
		end := d.Start + duration
		intervals = append(intervals, Interval{d.Start, &end})
	}
	extension, err := union(intervals, elapsed)
	if err != nil {
		return t, err
	}
	own, err := union(f.Own, elapsed)
	if err != nil {
		return t, err
	}
	t.Ceiling = b.Duration + time.Duration(b.MaxCalls)*(120*time.Second+b.Pacing) + delays
	t.Deadline = min(b.Duration+extension+own, t.Ceiling)
	t.AtCeiling = elapsed >= t.Ceiling
	t.OverBudget = elapsed >= t.Deadline
	return t, nil
}
