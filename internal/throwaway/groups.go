package throwaway

import (
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strconv"
	"syscall"
	"time"
)

// SweepOptions supplies process effects and the diagnostic destination. End
// must wait until the verified group has no executing members before returning.
type lookupFailure struct{ error }

func (e *lookupFailure) Unwrap() error { return e.error }

type SweepOptions struct {
	device deviceReader
	End    func(int) error
	Report io.Writer
}

// PrepareStart verifies publication before the first program starts. Once a
// group has been recorded, QE20 permits failed writes and memory is sufficient.
func (w *Workspace) PrepareStart() error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing {
		return errors.New("workspace is ending its groups")
	}
	if w.started {
		return nil
	}
	return w.publish(w.owner, w.groups)
}

// RecordGroup atomically records a live leader before handing an invocation to
// its caller. The caller ends the group before reaping the leader, then calls
// ForgetGroup.
func (w *Workspace) RecordGroup(p Process) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.closing {
		return errors.New("workspace is ending its groups")
	}
	if p.PID <= 0 || p.StartTime == "" {
		return errors.New("group identity required")
	}
	for _, g := range w.groups {
		if g.PID == p.PID {
			return errors.New("group already recorded")
		}
	}
	// Once Publish succeeded, QE20 keeps bookkeeping failures in memory.
	// Every change still attempts publication so a transient lock can recover.
	groups := append(append([]Process(nil), w.groups...), p)
	if err := w.publish(w.owner, groups); err != nil && w.owner.PID == 0 {
		return err
	}
	w.groups = groups
	w.started = true
	return nil
}

// ForgetGroup is called only after the invocation ended its group and reaped.
func (w *Workspace) ForgetGroup(pid int) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	groups := make([]Process, 0, len(w.groups))
	for _, g := range w.groups {
		if g.PID != pid {
			groups = append(groups, g)
		}
	}
	if err := w.publish(w.owner, groups); err != nil && w.owner.PID == 0 {
		return err
	}
	w.groups = groups
	return nil
}

func endRecorded(groups []Process, lookup ProcessLookup, opts SweepOptions) error {
	var problems error
	for _, g := range groups {
		start, err := lookup(g.PID)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			problems = errors.Join(problems, &lookupFailure{err})
			continue
		}
		if err != nil || start != g.StartTime {
			if _, err := fmt.Fprintf(opts.Report, "cannot verify recorded process group %d; not signalled\n", g.PID); err != nil {
				problems = errors.Join(problems, err)
			}
			continue
		}
		if err := opts.End(g.PID); err != nil {
			problems = errors.Join(problems, err)
		}
	}
	return problems
}

// EndGroups applies the same fail-safe identity rule as the startup sweep.
func (w *Workspace) EndGroups(report io.Writer) error {
	return w.endGroups(report, EndGroup)
}

// EndSteeringGroups gives recorded steering groups their termination grace.
func (w *Workspace) EndSteeringGroups(report io.Writer) error {
	return w.endGroups(report, EndSteeringGroup)
}

func (w *Workspace) endGroups(report io.Writer, end func(int) error) error {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closing = true
	if report == nil {
		report = os.Stderr
	}
	return endRecorded(w.groups, ProcessStart, SweepOptions{End: end, Report: report})
}

// GroupEnded observes the whole group without reaping its leader. Keeping the
// leader until cleanup prevents its PID from being reused for another group.
func GroupEnded(pid int) (bool, error) { live, err := groupLive(pid); return !live, err }

// EndLiveGroup gives the verified invocation group two seconds to handle TERM.
// Its caller keeps the leader unreaped until this function returns.
func EndLiveGroup(pid int) (sent bool, err error) {
	ended, err := GroupEnded(pid)
	if err != nil || ended {
		return false, err
	}
	err = syscall.Kill(-pid, syscall.SIGTERM)
	if err != nil && !errors.Is(err, syscall.ESRCH) && !errors.Is(err, syscall.EPERM) {
		return false, err
	}
	sent = err == nil
	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		ended, err = GroupEnded(pid)
		if err != nil || ended {
			return sent, err
		}
		time.Sleep(time.Millisecond)
	}
	return sent, EndGroup(pid)
}

// An executing leader proves the group is live without enumerating /proc.
func groupLiveAfterLeader(pid int, fields func(int) ([]string, error), scan func(int) (bool, error)) (bool, error) {
	f, err := fields(pid)
	if err == nil && f[2] == strconv.Itoa(pid) && f[0] != "Z" && f[0] != "X" {
		return true, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return scan(pid)
}

// scanGroupListings requires a stable pair of empty-of-live-member scans.
// Only the leader's session matters; host churn cannot prevent settling.
// A live member is sufficient evidence immediately; eight unsettled scans
// conservatively report live so callers retain control of their deadlines.
func scanGroupListings(pid int, list func() ([]int, error), fields func(int) ([]string, error)) (bool, error) {
	var previous []int
	scanned := false
	for attempt := 0; attempt < 8; attempt++ {
		if attempt > 0 {
			time.Sleep(time.Millisecond)
		}
		ids, err := list()
		if err != nil {
			return false, err
		}
		var sessionIDs []int
		for _, id := range ids {
			f, err := fields(id)
			if errors.Is(err, os.ErrNotExist) {
				continue
			}
			if err != nil {
				return false, err
			}
			if f[3] != strconv.Itoa(pid) {
				continue
			}
			sessionIDs = append(sessionIDs, id)
			group, err := strconv.Atoi(f[2])
			if err != nil {
				return false, err
			}
			if group == pid && f[0] != "Z" && f[0] != "X" {
				return true, nil
			}
		}
		if scanned && slices.Equal(previous, sessionIDs) {
			return false, nil
		}
		previous = append([]int(nil), sessionIDs...)
		scanned = true
	}
	// Unsettled membership is not evidence that the group ended.
	return true, nil
}

// EndSteeringGroup stops a steering group with TERM and a two-second grace.
func EndSteeringGroup(pid int) error {
	_, err := EndLiveGroup(pid)
	return err
}

// EndImmediateGroup ends a group without a termination grace.
func EndImmediateGroup(pid int) (bool, error) {
	ended, err := GroupEnded(pid)
	if err != nil || ended {
		return false, err
	}
	err = syscall.Kill(-pid, syscall.SIGKILL)
	if errors.Is(err, syscall.ESRCH) {
		return false, EndGroup(pid)
	}
	if err != nil && !errors.Is(err, syscall.EPERM) {
		return false, err
	}
	return err == nil, EndGroup(pid)
}
