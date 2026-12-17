package steering

import (
	"errors"
	"fmt"
	"slices"
	"sync"
)

// ErrBeforePrompt distinguishes launch evidence from trial evidence.
var ErrBeforePrompt = errors.New("trial evidence before prompt-sent mark")

// RowEvidence records when an errored row first applied.
type RowEvidence struct {
	Row      string
	AfterEnd bool
}

// TrialSnapshot is an independent copy of the trial's locked observations.
type TrialSnapshot struct {
	End      string
	Cost     *string
	Evidence []RowEvidence
}

// TrialLog owns the launching, running and ended phases under one mutex.
// Construct it with NewTrialLog. It performs no I/O and never stops an agent.
type TrialLog struct {
	mu       sync.Mutex
	phase    string
	end      string
	stopRow  string
	cost     *string
	evidence []RowEvidence
	stop     chan struct{}
}

// NewTrialLog starts a trial in the launching phase.
func NewTrialLog() *TrialLog { return &TrialLog{phase: "launching", stop: make(chan struct{})} }

// PromptSent stores the prompt-sent mark. Calls outside launching return an error.
func (l *TrialLog) PromptSent() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase != "launching" {
		return errors.New("prompt already marked")
	}
	l.phase = "running"
	return nil
}

// AcceptCall permits launch calls and calls while the trial is running.
// Every end, including the agent's own end, withholds later calls.
func (l *TrialLog) AcceptCall() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.phase != "ended"
}

// AcceptOpenedCall rechecks a call after its relay window is acknowledged.
// Only the call already acknowledged when relay_failure stopped the trial may
// still reach the subject. Later evidence does not change the stopping row;
// new arrivals must still use AcceptCall.
func (l *TrialLog) AcceptOpenedCall() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.phase != "ended" || l.stopRow == "relay_failure"
}

// Stop is closed exactly once when evidence stops a running trial.
func (l *TrialLog) Stop() <-chan struct{} { return l.stop }

// ReportEvidence rejects launch evidence, unknown rows and the two rows decided
// only once a trial has ended, call_mismatch and recovered. Ended evidence is
// retained without changing the end or cost. api_retry never requests a stop.
func (l *TrialLog) ReportEvidence(row string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.phase == "launching" {
		return ErrBeforePrompt
	}
	retry := row == "api_retry"
	if retry {
		row = "model_service"
	}
	if !slices.Contains(trialRowOrder, row) || row == "call_mismatch" || row == "recovered" {
		return fmt.Errorf("trial row %q cannot be reported", row)
	}
	after := l.phase == "ended" || retry
	found := false
	for i := range l.evidence {
		if l.evidence[i].Row == row {
			l.evidence[i].AfterEnd = l.evidence[i].AfterEnd && after
			found = true
			break
		}
	}
	if !found {
		l.evidence = append(l.evidence, RowEvidence{Row: row, AfterEnd: after})
	}
	if !after {
		l.stopRow = row
		l.end = "harness_stop"
		if row == "operator_interrupt" {
			l.end = "interrupt"
		}
		l.cost = nil
		l.phase = "ended"
		close(l.stop)
	}
	return nil
}

// AgentEnd rejects calls before the prompt and unknown end kinds. Once ended,
// later calls are ignored. LS29 excludes reported cost for three end kinds.
func (l *TrialLog) AgentEnd(end string, cost *string) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !slices.Contains([]string{"result", "turn_limit", "dollar_limit", "timeout", "harness_stop", "interrupt", "no_result"}, end) {
		return fmt.Errorf("unknown trial end %q", end)
	}
	if l.phase == "ended" {
		return nil
	}
	if l.phase != "running" {
		return ErrBeforePrompt
	}
	l.phase = "ended"
	l.end = end
	if end != "timeout" && end != "no_result" && end != "interrupt" && cost != nil {
		v := *cost
		l.cost = &v
	}
	return nil
}

// Snapshot copies the cost and evidence; callers cannot mutate the log.
func (l *TrialLog) Snapshot() TrialSnapshot {
	l.mu.Lock()
	defer l.mu.Unlock()
	s := TrialSnapshot{End: l.end, Evidence: slices.Clone(l.evidence)}
	if l.cost != nil {
		v := *l.cost
		s.Cost = &v
	}
	return s
}

// runLevelRows are the rows that end the whole run. They come first in the
// order that picks a trial's row.
var runLevelRows = []string{"operator_interrupt", "claude_credential_seen", "relay_failure", "request_bound", "usage_limit"}

var trialRowOrder = append(slices.Clone(runLevelRows), "recovered", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode", "call_mismatch", "gateway_failure", "record_bound")
