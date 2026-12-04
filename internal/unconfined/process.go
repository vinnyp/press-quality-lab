package unconfined

import (
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Invocation runs only an already staged copy. Input is nil for CLI and
// computations; an MCP caller supplies its engine pipe. No shell is inserted.
type Invocation struct {
	Copy      throwaway.LiveCopy
	Args      []string
	Settings  Settings
	Directory string
	Input     *os.File
	Budget    Budget
	Relay     Intervals
}

// Result is raw evidence; U11a applies the live decision table.
type Result struct {
	PID                        int
	Stdout, Stderr             []byte
	StdoutSeen, StderrSeen     int64
	ExitCode                   int
	Signal                     syscall.Signal
	CouldNotStart, CopyChanged bool
	Timing                     Timing
}

// Source owns workspace lifetime and the grade-wide control observation.
// A caller must take NewGuard before Observe and Changes after its last run.

func refuseRoot(uid int) error {
	if uid == 0 {
		return fmt.Errorf("refuse to run as root")
	}
	return nil
}
func (s *Source) Observe(inv Invocation) (result Result, err error) {
	uid := os.Geteuid()
	if s.effectiveUID != nil {
		uid = s.effectiveUID()
	}
	if err = refuseRoot(uid); err != nil {
		return result, err
	}
	if s.Workspace == nil {
		return result, fmt.Errorf("workspace required")
	}
	if _, err = inv.Budget.Measure(0, RelayFacts{}, s.KnownFastWithin); err != nil {
		return result, err
	}
	changed, e := inv.Copy.Changed()
	if changed || e != nil {
		result.CopyChanged = true
		return result, nil
	}
	env, err := Environment(inv.Settings)
	if err != nil {
		return result, err
	}
	input := inv.Input
	if input == nil {
		input, err = throwaway.NullInput()
		if err != nil {
			return result, err
		}
		defer func() { err = errors.Join(err, input.Close()) }()
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		return result, err
	}
	defer func() { err = errors.Join(err, outR.Close()) }()
	errR, errW, err := os.Pipe()
	if err != nil {
		return result, errors.Join(err, outW.Close())
	}
	defer func() { err = errors.Join(err, errR.Close()) }()
	start := time.Now()
	proc, e := os.StartProcess(inv.Copy.Path, append([]string{inv.Copy.Path}, inv.Args...), &os.ProcAttr{Dir: inv.Directory, Env: env, Files: []*os.File{input, outW, errW}, Sys: &syscall.SysProcAttr{Setsid: true}})
	err = errors.Join(outW.Close(), errW.Close())
	if e != nil {
		result.CouldNotStart = true
		return result, err
	}
	result.PID = proc.Pid
	// Start identity is kept until EndGroup completes; Wait never races it.
	identity, e := throwaway.ProcessStart(proc.Pid)
	if e == nil {
		e = s.Workspace.RecordGroup(throwaway.Process{PID: proc.Pid, StartTime: identity})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var outErr, errErr error
	go func() { defer wg.Done(); result.Stdout, result.StdoutSeen, outErr = capture(outR) }()
	go func() { defer wg.Done(); result.Stderr, result.StderrSeen, errErr = capture(errR) }()
	if e == nil && err == nil {
		for {
			exited, pollErr := throwaway.ProcessExited(proc.Pid)
			if pollErr != nil {
				e = pollErr
				break
			}
			facts := RelayFacts{}
			if inv.Relay != nil {
				facts, e = inv.Relay.Snapshot()
				if e != nil {
					break
				}
			}
			result.Timing, e = inv.Budget.Measure(time.Since(start), facts, s.KnownFastWithin)
			if e != nil || exited || result.Timing.OverBudget || result.Timing.AtCeiling {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	endErr := throwaway.EndGroup(proc.Pid)
	state, waitErr := proc.Wait()
	// Escaped descendants may keep a pipe open; bound their drain as QL34's limit.
	outDeadline := outR.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	errDeadline := errR.SetReadDeadline(time.Now().Add(100 * time.Millisecond))
	wg.Wait()
	var forgetErr error
	if endErr == nil && waitErr == nil {
		forgetErr = s.Workspace.ForgetGroup(proc.Pid)
	}
	if state != nil {
		result.ExitCode = state.ExitCode()
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			result.Signal = status.Signal()
		}
	}
	return result, errors.Join(err, e, endErr, waitErr, outDeadline, errDeadline, outErr, errErr, forgetErr)
}
func capture(r io.Reader) ([]byte, int64, error) {
	head := make([]byte, 0, 1<<20)
	var seen int64
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		seen += int64(n)
		keep := min(n, (1<<20)-len(head))
		head = append(head, buf[:keep]...)
		if err == io.EOF || errors.Is(err, os.ErrDeadlineExceeded) {
			return head, seen, nil
		}
		if err != nil {
			return head, seen, err
		}
	}
}

// ControlRunner runs the engine's private copy in its immediate-exit mode.
// U18 supplies that mode; tests supply a bounded stub with explicit exit facts.
type ControlRunner interface {
	RunControl() (time.Duration, int, error)
}

func KnownFast(r ControlRunner, over bool) (bool, error) {
	if err := knownFastOverride(over); err != nil {
		return false, err
	}
	within := true
	for range 5 {
		elapsed, code, err := r.RunControl()
		if errors.Is(err, errControlOver) {
			within = false
			continue
		}
		if err != nil {
			return false, err
		}
		if code != 0 || elapsed < 0 {
			return false, fmt.Errorf("known-fast control did not exit successfully")
		}
		within = within && elapsed <= 2*time.Second
	}
	return within && !over, nil
}

// Calibrate runs the private engine copy's immediate-exit mode five times.
// The command layer supplies its hidden mode arguments without coupling this
// package to cmd or the offline confinement implementation.
func (s *Source) Calibrate(engine throwaway.LiveCopy, args []string, settings Settings, over bool) (bool, error) {
	if err := refuseRoot(os.Geteuid()); err != nil {
		return false, err
	}
	if s.Workspace == nil {
		return false, fmt.Errorf("workspace required")
	}
	s.KnownFastWithin = false
	within, err := KnownFast(&engineControl{source: s, engine: engine, args: args, settings: settings}, over)
	if err == nil {
		s.KnownFastWithin = within
	}
	return within, err
}

var errControlOver = errors.New("known-fast control exceeded its bound")

type engineControl struct {
	source   *Source
	engine   throwaway.LiveCopy
	args     []string
	settings Settings
}

func (c *engineControl) RunControl() (time.Duration, int, error) {
	home, err := c.source.Workspace.LiveHome("")
	if err != nil {
		return 0, 0, err
	}
	settings := c.settings
	settings.Home = home
	settings.Credentials = nil
	settings.NeedsCredential = false
	run, err := c.source.Observe(Invocation{Copy: c.engine, Args: c.args, Settings: settings, Budget: Budget{Duration: 2 * time.Second}})
	if err != nil {
		return 0, 0, err
	}
	if run.CouldNotStart || run.CopyChanged {
		return 0, 0, fmt.Errorf("known-fast control unavailable")
	}
	if run.Timing.OverBudget {
		return run.Timing.Elapsed, run.ExitCode, errControlOver
	}
	return run.Timing.Elapsed, run.ExitCode, nil
}
