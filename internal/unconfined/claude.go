package unconfined

import (
	"errors"
	"fmt"
	"os"
	"sync"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// ClaudeOptions describes a process only; Args excludes argv[0]. Environment is
// exact, including when empty. Callbacks run on the readers and must return
// promptly; they may call Stop, but must not call Drain or Wait. Scan and Found
// can run concurrently for the two channels.
type ClaudeOptions struct {
	Path, Directory   string
	Args, Environment []string
	StderrLimit       int
	// ScanOverlap is the longest byte string Scan can match. It must be positive.
	ScanOverlap int
	// LineLimit bounds retained stdout bytes per line. Line receives the full
	// byte count, including the ending, even when bytes are omitted. It must be positive.
	LineLimit int
	// Chunk receives a copy of each raw read before scanning or line splitting.
	// Calls are ordered within each channel and may overlap across channels.
	Chunk func(channel string, data []byte)
	// Partial receives the running byte count of an unfinished stdout line,
	// after scanning each read. It may request Stop; scanning continues.
	Partial func(int)
	Line    func([]byte, int)
	Scan    func([]byte) bool
	Found   func(string)
	// PartialEnding bounds one whole drain: how long a drain requested by
	// Drain may keep reading, including while it waits for the ending of an
	// unfinished stdout line, before it returns. Zero or negative means 10 ms.
	// A longer bound only lets a test make a late writer deterministic.
	PartialEnding time.Duration
}

// defaultPartialEnding is the drain bound when PartialEnding is not set.
const defaultPartialEnding = 10 * time.Millisecond

// drainBound resolves PartialEnding to the bound a drain uses.
func (o ClaudeOptions) drainBound() time.Duration {
	if o.PartialEnding <= 0 {
		return defaultPartialEnding
	}
	return o.PartialEnding
}

// ClaudeProcess owns its input, two readers and the group termination owner.
// The caller may write Input until Wait returns; CloseInput ends its input.
type ClaudeProcess struct {
	Input          *os.File
	PID            int
	StartTime      string
	StartErr       error
	stop           chan struct{}
	done           chan struct{}
	once           sync.Once
	inputOnce      sync.Once
	inputErr       error
	stdout, stderr *claudeReader
	result         ClaudeResult
}

// ClaudeResult reports observed process and pipe facts without a trial verdict.
type ClaudeResult struct {
	State             *os.ProcessState
	StopRequested     bool
	GroupMayBeRunning bool
	Stderr            []byte
	Err               error
}

// StartClaude starts an executable through the checked unconfined launcher.
func StartClaude(o ClaudeOptions) (*ClaudeProcess, error) {
	return startClaude(o, throwaway.ProcessStart)
}

func startClaude(o ClaudeOptions, processStart func(int) (string, error)) (*ClaudeProcess, error) {
	if o.ScanOverlap <= 0 {
		return nil, fmt.Errorf("scan overlap must be positive")
	}
	if o.LineLimit <= 0 {
		return nil, fmt.Errorf("line limit must be positive")
	}
	if o.StderrLimit < 0 {
		return nil, fmt.Errorf("negative stderr limit")
	}
	var files []*os.File
	for range 3 {
		r, w, err := os.Pipe()
		if err != nil {
			for _, f := range files {
				err = errors.Join(err, f.Close())
			}
			return nil, err
		}
		files = append(files, r, w)
	}
	proc, err := (Launcher{}).StartInDirectory(o.Path, o.Directory, append([]string{o.Path}, o.Args...), append([]string{}, o.Environment...), []*os.File{files[0], files[3], files[5]})
	if err != nil {
		for _, f := range files {
			err = errors.Join(err, f.Close())
		}
		return nil, err
	}
	start, startErr := processStart(proc.Pid)
	closeErr := errors.Join(files[0].Close(), files[3].Close(), files[5].Close())
	p := &ClaudeProcess{Input: files[1], PID: proc.Pid, StartTime: start, StartErr: startErr, stop: make(chan struct{}), done: make(chan struct{})}
	p.stdout = newClaudeReader(files[2], "stdout", o)
	p.stderr = newClaudeReader(files[4], "stderr", o)
	go p.stdout.run()
	go p.stderr.run()
	go p.own(proc, closeErr)
	return p, nil
}

// Stop records and requests a stop without waiting for a reader or owner.
func (p *ClaudeProcess) Stop() { p.once.Do(func() { close(p.stop) }) }

// CloseInput is safe to repeat, including concurrently with process cleanup.
func (p *ClaudeProcess) CloseInput() error {
	p.inputOnce.Do(func() { p.inputErr = p.Input.Close() })
	return p.inputErr
}

// Drain waits for the stdout reader to consume currently available complete
// lines, allowing a short bound for an incomplete line's ending. It also
// drains waiting stderr. Callbacks must return promptly.
func (p *ClaudeProcess) Drain() error {
	return errors.Join(p.stderr.drain(), p.stdout.drain())
}

// Wait returns after reaping and bounded pipe draining. It may be called again.
func (p *ClaudeProcess) Wait() ClaudeResult {
	<-p.done
	r := p.result
	r.Stderr = append([]byte(nil), r.Stderr...)
	return r
}

func (p *ClaudeProcess) own(proc *os.Process, launchErr error) {
	p.ownWith(proc, launchErr, claudeProcessOps{throwaway.ProcessExited, throwaway.EndLiveGroup, throwaway.GroupEnded, proc.Wait})
}

// claudeProcessOps keeps fault and non-ending process tests off real processes.
type claudeProcessOps struct {
	exited func(int) (bool, error)
	end    func(int) (bool, error)
	ended  func(int) (bool, error)
	wait   func() (*os.ProcessState, error)
}

func (p *ClaudeProcess) ownWith(proc *os.Process, launchErr error, ops claudeProcessOps) {
	ticker := time.NewTicker(time.Millisecond)
	defer ticker.Stop()
	err := launchErr
	waiting := true
	for waiting {
		select {
		case <-p.stop:
			waiting = false
		case <-ticker.C:
			exited, e := ops.exited(proc.Pid)
			err = errors.Join(err, e)
			if exited || e != nil {
				waiting = false
			}
		}
	}
	_, endErr := ops.end(proc.Pid)
	ended, groupErr := ops.ended(proc.Pid)
	var state *os.ProcessState
	var waitErr error
	if ended && groupErr == nil {
		state, waitErr = ops.wait()
	}
	// Match process.go's drain bound, including escaped children holding a pipe.
	deadline := time.Now().Add(100 * time.Millisecond)
	outDeadlineErr := p.stdout.end(deadline)
	errDeadlineErr := p.stderr.end(deadline)
	inputErr := p.CloseInput()
	<-p.stdout.done
	<-p.stderr.done
	requested := false
	select {
	case <-p.stop:
		requested = true
	default:
	}
	p.result = ClaudeResult{State: state, StopRequested: requested, GroupMayBeRunning: !ended || groupErr != nil, Stderr: p.stderr.kept, Err: errors.Join(err, endErr, groupErr, waitErr, inputErr, outDeadlineErr, errDeadlineErr, p.stdout.err, p.stderr.err)}
	close(p.done)
}
