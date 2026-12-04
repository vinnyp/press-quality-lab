package throwaway

import (
	"errors"
	"fmt"
	"io"
	"os"
	"syscall"
	"time"
)

// SweepOptions supplies process effects and the diagnostic destination. End
// must wait until the verified group has no executing members before returning.
type lookupFailure struct{ error }

func (e *lookupFailure) Unwrap() error { return e.error }

type SweepOptions struct {
	End    func(int) error
	Report io.Writer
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
	groups := append(append([]Process(nil), w.groups...), p)
	if err := w.publish(w.owner, groups); err != nil {
		return err
	}
	w.groups = groups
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
	if err := w.publish(w.owner, groups); err != nil {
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
	w.mu.Lock()
	defer w.mu.Unlock()
	w.closing = true
	if report == nil {
		report = os.Stderr
	}
	return endRecorded(w.groups, ProcessStart, SweepOptions{End: EndGroup, Report: report})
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
	if err == nil && f[0] != "Z" && f[0] != "X" {
		return true, nil
	}
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return false, err
	}
	return scan(pid)
}
