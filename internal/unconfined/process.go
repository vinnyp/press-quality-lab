package unconfined

import (
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// Invocation runs an already staged CLI or computation copy, without a shell.
// A nil Input selects the null device.
type Invocation struct {
	// ImmediateKill ends the group with SIGKILL as soon as its leader exits
	// or the budget expires. Offline runs need a settled observation; live
	// grading keeps its existing whole-group lifetime and TERM grace instead.
	ImmediateKill bool
	Copy          throwaway.LiveCopy
	// SystemExecutable is QA4's absolute system computation, run in place.
	// It is never inspected or checked against a digest before launch.
	SystemExecutable string
	Args             []string
	Settings         Settings
	Directory        string
	Input            *os.File
	// CloseInputAfterStart transfers ownership of Input for the launch attempt.
	CloseInputAfterStart bool
	Budget               Budget
	Relay                Intervals
	// RelayAt binds relay offsets to the same monotonic origin as Elapsed.
	// A caller cannot know the launch clock before Observe has prepared pipes.
	RelayAt func(time.Time) Intervals

	// endImmediateGroup lets package tests order exit between the sample and kill.
	endImmediateGroup func(int) (bool, error)
}

// Result is raw evidence; U11a applies the live decision table.
type Result struct {
	// OutputCutAfterExit reports an inherited writer cut after the 100 ms
	// post-exit drain grace, when ImmediateKill is selected.
	GroupLeft                  bool
	OutputCutAfterExit         bool
	PID                        int
	Started                    time.Time
	Stdout, Stderr             []byte
	StdoutSeen, StderrSeen     int64
	ExitCode                   int
	Signal                     syscall.Signal
	CouldNotStart, CopyChanged bool
	HomeUnavailable            bool
	Timing                     Timing
	EngineKilled               bool
	StdoutCut, StderrCut       bool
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
	if result.Timing, err = inv.Budget.Measure(0, RelayFacts{}, s.KnownFastWithin); err != nil {
		return result, err
	}
	workspace, e := s.Workspace.ResolveHome(s.Workspace.Path())
	if errors.Is(e, throwaway.ErrWorkspaceUnavailable) {
		result.HomeUnavailable = true
		return result, nil
	}
	if e != nil {
		return result, e
	}
	executable := inv.SystemExecutable
	if executable != "" {
		if !SystemExecutable(executable) {
			return result, fmt.Errorf("system executable outside allowed directories")
		}
	} else {
		executable = inv.Copy.Path
		changed, e := inv.Copy.Changed()
		if changed || e != nil {
			result.CopyChanged = true
			return result, nil
		}
	}
	// A computation supplies a descriptor-resolved home; other callers retain
	// the workspace's original spelling. Map either back into the pinned root.
	relative, e := filepath.Rel(s.Workspace.Path(), inv.Settings.Home)
	if e != nil || !filepath.IsLocal(relative) || relative == "." {
		relative, e = filepath.Rel(workspace, inv.Settings.Home)
	}
	if e != nil || !filepath.IsLocal(relative) || relative == "." {
		return result, fmt.Errorf("home must be inside workspace")
	}
	home, e := s.Workspace.ResolveHome(filepath.Join(s.Workspace.Path(), relative))
	if errors.Is(e, throwaway.ErrWorkspaceUnavailable) {
		result.HomeUnavailable = true
		return result, nil
	}
	if e != nil {
		return result, e
	}
	if inv.Directory == "" {
		inv.Directory = home
	}
	env, err := Environment(inv.Settings)
	if err != nil {
		return result, err
	}
	if err := s.Workspace.PrepareStart(); err != nil {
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
	if e := closeInherited(); e != nil {
		return result, errors.Join(e, outW.Close(), errW.Close())
	}
	start := time.Now()
	result.Started = start
	if inv.RelayAt != nil {
		inv.Relay = inv.RelayAt(start)
	}
	proc, e := os.StartProcess(executable, append([]string{executable}, inv.Args...), &os.ProcAttr{Dir: inv.Directory, Env: env, Files: []*os.File{input, outW, errW}, Sys: &syscall.SysProcAttr{Setsid: true}})
	err = errors.Join(outW.Close(), errW.Close())
	if inv.CloseInputAfterStart {
		err = errors.Join(err, input.Close())
	}
	if e != nil {
		result.CouldNotStart = true
		return result, err
	}
	result.PID = proc.Pid
	// A group started just before the engine is killed may not be recorded.
	// The subject can rewrite its run's process.json; this is not confinement.
	// Start identity is kept until EndGroup completes; Wait never races it.
	identity, e := throwaway.ProcessStart(proc.Pid)
	if e == nil {
		e = s.Workspace.RecordGroup(throwaway.Process{PID: proc.Pid, StartTime: identity})
	}
	var wg sync.WaitGroup
	wg.Add(2)
	var outErr, errErr error
	var outPostExit, errPostExit bool
	go func() {
		defer wg.Done()
		result.Stdout, result.StdoutSeen, result.StdoutCut, outPostExit, outErr = captureMode(outR, inv.ImmediateKill)
	}()
	go func() {
		defer wg.Done()
		result.Stderr, result.StderrSeen, result.StderrCut, errPostExit, errErr = captureMode(errR, inv.ImmediateKill)
	}()
	if e == nil && err == nil {
		for {
			var exited bool
			var pollErr error
			if inv.ImmediateKill {
				exited, pollErr = throwaway.ProcessExited(proc.Pid)
			} else {
				exited, pollErr = throwaway.GroupEnded(proc.Pid)
			}
			if pollErr != nil {
				e = pollErr
				break
			}
			elapsed := time.Since(start)
			facts := RelayFacts{}
			if inv.Relay != nil {
				facts, e = inv.Relay.Snapshot()
				if e != nil {
					break
				}
			}
			result.Timing, e = inv.Budget.Measure(elapsed, facts, s.KnownFastWithin)
			if e != nil || exited || result.Timing.OverBudget || result.Timing.AtCeiling {
				break
			}
			time.Sleep(time.Millisecond)
		}
	}
	var sent bool
	var leaderExited bool
	var endErr error
	groupDeadline := time.Now().Add(5 * time.Second)
	if inv.ImmediateKill {
		// Sample before signalling, while the unreaped leader pins the group.
		exited, lookupErr := throwaway.ProcessExited(proc.Pid)
		end := inv.endImmediateGroup
		if end == nil {
			end = throwaway.EndImmediateGroup
		}
		_, endErr = end(proc.Pid)
		endErr = errors.Join(lookupErr, endErr)
		leaderExited = exited
	} else {
		sent, endErr = throwaway.EndLiveGroup(proc.Pid)
		result.EngineKilled = sent
	}
	// The group may exit naturally between the last sample and termination.
	// QL42 reads stop flags only when the engine actually ended the run.
	if !inv.ImmediateKill && !result.EngineKilled && endErr == nil {
		result.Timing.OverBudget = false
		result.Timing.AtCeiling = false
	}
	state, waitErr := proc.Wait()
	if inv.ImmediateKill {
		var groupErr error
		result.GroupLeft, groupErr = waitOfflineGroup(proc.Pid, groupDeadline, offlineGroupExists)
		if result.GroupLeft {
			// A group that stayed alive is evidence for QH23, not a failed grade.
			endErr = nil
		} else {
			endErr = errors.Join(endErr, groupErr)
		}
	}
	// Escaped descendants may keep a pipe open; bound their drain as QL34's limit.
	deadline := time.Now().Add(100 * time.Millisecond)
	outDeadline := outR.SetReadDeadline(deadline)
	if !inv.ImmediateKill {
		deadline = time.Now().Add(100 * time.Millisecond)
	}
	errDeadline := errR.SetReadDeadline(deadline)
	wg.Wait()
	result.OutputCutAfterExit = outPostExit || errPostExit
	var forgetErr error
	if endErr == nil && waitErr == nil && !result.GroupLeft {
		forgetErr = s.Workspace.ForgetGroup(proc.Pid)
	}
	if state != nil {
		result.ExitCode = state.ExitCode()
		if status, ok := state.Sys().(syscall.WaitStatus); ok && status.Signaled() {
			result.Signal = status.Signal()
		}
	}
	if inv.ImmediateKill {
		result.EngineKilled = !leaderExited && result.Signal == syscall.SIGKILL
		if !result.EngineKilled && endErr == nil {
			result.Timing.OverBudget = false
			result.Timing.AtCeiling = false
		}
	}
	return result, errors.Join(err, e, endErr, waitErr, outDeadline, errDeadline, outErr, errErr, forgetErr)
}

// SystemExecutable reports whether name is absolute, clean and under /bin or /usr/bin.
func SystemExecutable(name string) bool {
	return filepath.IsAbs(name) && filepath.Clean(name) == name && (strings.HasPrefix(name, "/bin/") || strings.HasPrefix(name, "/usr/bin/"))
}

func capture(r io.Reader) ([]byte, int64, bool, error) {
	head, seen, cut, _, err := captureMode(r, false)
	return head, seen, cut, err
}

func captureMode(r io.Reader, immediateKill bool) ([]byte, int64, bool, bool, error) {
	var head []byte
	var seen int64
	buf := make([]byte, 32<<10)
	for {
		n, err := r.Read(buf)
		if immediateKill && errors.Is(err, os.ErrDeadlineExceeded) {
			// A delayed goroutine may see its deadline after all writers closed.
			// HUP lets us drain queued bytes and EOF without extending a live writer.
			if reader, ok := r.(*os.File); ok {
				raw, rawErr := reader.SyscallConn()
				if rawErr == nil {
					rawErr = raw.Control(func(fd uintptr) {
						hungUp, pollErr := pipeHungUp(int(fd))
						if pollErr != nil {
							err = pollErr
							return
						}
						if hungUp {
							for {
								n, err = syscall.Read(int(fd), buf)
								if err != syscall.EINTR {
									break
								}
							}
							if n < 0 {
								n = 0
							}
							if err == nil && n == 0 {
								err = io.EOF
							}
							if err == syscall.EAGAIN {
								err = os.ErrDeadlineExceeded
							}
						}
					})
				}
				if rawErr != nil {
					err = rawErr
				}
			}
		}
		seen += int64(n)
		keep := min(n, (1<<20)-len(head))
		if len(head)+keep > cap(head) {
			grown := make([]byte, len(head), min(1<<20, max(len(head)+keep, 2*cap(head))))
			copy(grown, head)
			head = grown
		}
		head = append(head, buf[:keep]...)
		if err == io.EOF {
			return head, seen, seen > 1<<20, false, nil
		}
		if errors.Is(err, os.ErrDeadlineExceeded) {
			return head, seen, !immediateKill || seen > 1<<20, immediateKill, nil
		}
		if err != nil {
			return head, seen, true, false, err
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
	uid := os.Geteuid()
	if s.effectiveUID != nil {
		uid = s.effectiveUID()
	}
	if err := refuseRoot(uid); err != nil {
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
