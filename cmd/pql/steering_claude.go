package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// Allow TERM grace and KILL confirmation, plus five seconds for group-ended
// scans, pipe draining, store fsync and trial directory removal.
const claudeStopBound = 2*time.Second + 5*time.Second + 5*time.Second

type steeringClaude struct {
	copy                       store.ClaudeCodeCopy
	model, command, credential string
	credentialEnv              string
	arguments                  []string
	workspace                  *throwaway.Workspace
	scan                       func(string) bool
	claudeCredential           func(string) bool
	overlap                    int
	mu                         sync.Mutex
	process                    *unconfined.ClaudeProcess
	processDone                <-chan struct{}
	cleanup                    *claudeCleanup
	processPID                 int // retained after reaping for group cleanup evidence
	trial                      *throwaway.ClaudeTrial
	recorded                   bool
	outputMu                   sync.Mutex
	parser                     *steering.Stream
	options                    agent.LaunchOptions
	ended                      chan struct{}
	end                        string
	timeout                    time.Duration
	stopBound                  time.Duration
	streamObserve              func(string, []byte)
	controlObserve             func(string, string)
	fixedEnd                   func() string
	credentialFound            func()
	streamStop                 func(string)
	// partialEnding is passed to unconfined.ClaudeOptions.PartialEnding. Only a
	// test sets it, on its own instance; zero keeps the 10 ms default.
	partialEnding time.Duration
}

// claudeCleanup is owned by the waiter. Closing request asks for cleanup after
// reaping, even when a Stop caller has already reached its bound.
type claudeCleanup struct {
	request   chan struct{}
	done      chan struct{}
	err       error
	resultErr error
}

var _ agent.Agent = (*steeringClaude)(nil)
var _ agent.OutputDrainer = (*steeringClaude)(nil)
var _ agent.CredentialScanner = (*steeringClaude)(nil)

func newSteeringClaude(copy store.ClaudeCodeCopy, model, command string, arguments []string, credential, credentialEnv string, workspace *throwaway.Workspace, timeout time.Duration) *steeringClaude {
	matcher := livemask.New([]livemask.Credential{{Value: credential, Secret: true}}, nil)
	overlap := 1
	for _, form := range livemask.EncodeForms(credential) {
		overlap = max(overlap, len(form.Text))
	}
	return &steeringClaude{stopBound: claudeStopBound, timeout: timeout, copy: copy, model: model, command: command, arguments: append([]string(nil), arguments...), credential: credential, credentialEnv: credentialEnv, workspace: workspace, claudeCredential: matcher.ContainsCredential, scan: matcher.ContainsCredential, overlap: overlap}
}

func (a *steeringClaude) ContainsClaudeCredential(s string) bool { return a.claudeCredential(s) }

// Drain establishes a barrier on the process reader before the gateway asks
// the trial log whether a call can proceed.
func (a *steeringClaude) Drain() error {
	a.mu.Lock()
	p := a.process
	a.mu.Unlock()
	if p == nil {
		return nil
	}
	return p.Drain()
}

func (a *steeringClaude) Send(ctx context.Context, text string) (out agent.Observations, err error) {
	a.mu.Lock()
	p := a.process
	done := a.processDone
	cleanup := a.cleanup
	a.mu.Unlock()
	if p == nil {
		return out, &agent.PromptWriteError{Cause: errors.New("claude code is not running")}
	}
	stopWaitExpired := false
	defer func() {
		if !stopWaitExpired {
			err = errors.Join(err, a.Stop())
		}
	}()
	if ctx.Err() != nil {
		p.Stop()
		return out, ctx.Err()
	}
	type promptMessage struct {
		Role    string `json:"role"`
		Content string `json:"content"`
	}
	wire, marshalErr := json.Marshal(struct {
		Type    string        `json:"type"`
		Message promptMessage `json:"message"`
	}{Type: "user", Message: promptMessage{Role: "user", Content: text}})
	if marshalErr != nil {
		return out, &agent.PromptWriteError{Cause: marshalErr}
	}
	a.outputMu.Lock()
	a.parser = steering.NewStream(a.options.Served)
	a.ended = make(chan struct{})
	a.end = ""
	ended := a.ended
	a.outputMu.Unlock()
	writeCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		<-writeCtx.Done()
		if ctx.Err() != nil {
			p.Stop()
		}
	}()
	deadline := time.Now().Add(a.timeout)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	if e := p.Input.SetWriteDeadline(deadline); e != nil {
		return out, &agent.PromptWriteError{Cause: e}
	}
	a.outputMu.Lock()
	if _, e := p.Input.Write(append(wire, '\n')); e != nil {
		a.outputMu.Unlock()
		if ctx.Err() != nil {
			return out, ctx.Err()
		}
		return out, &agent.PromptWriteError{Cause: e}
	}
	if a.streamObserve != nil {
		a.streamObserve("stdin", []byte(text))
	}
	a.outputMu.Unlock()
	if e := p.CloseInput(); e != nil {
		return out, &agent.PromptWriteError{Cause: e}
	}
	timer := time.NewTimer(a.timeout)
	defer timer.Stop()
	fallback := "no_result"
	select {
	case <-ended:
	case <-done:
	case <-timer.C:
		fallback = "timeout"
		if e := p.Drain(); e != nil {
			return out, &steeringEngineFault{e}
		}
		a.outputMu.Lock()
		a.establishEnd("timeout", nil, p)
		a.outputMu.Unlock()
	case <-ctx.Done():
		p.Stop()
	}
	select {
	case <-done:
	case <-ctx.Done():
		p.Stop()
		stopTimer := time.NewTimer(a.stopBound)
		defer stopTimer.Stop()
		select {
		case <-done:
		case <-stopTimer.C:
			stopWaitExpired = true
			// The waiter still owns cleanup; do not spend a second stop bound.
			a.mu.Lock()
			select {
			case <-cleanup.request:
			default:
				close(cleanup.request)
			}
			a.mu.Unlock()
			err = &steeringEngineFault{errors.New("claude code interrupt stop bound reached")}
		}
	}
	if err == nil && cleanup != nil {
		err = cleanup.resultErr
	}
	a.outputMu.Lock()
	defer a.outputMu.Unlock()
	if err != nil && ctx.Err() == nil {
		return out, err
	}
	if a.end == "" && ctx.Err() == nil {
		a.establishEnd(fallback, nil, p)
	}
	if ctx.Err() != nil {
		fallback = "interrupt"
	}
	out = a.parser.Finish(fallback)
	out.Text, out.Sampling = text, json.RawMessage("null")
	return out, errors.Join(err, ctx.Err())
}

func (a *steeringClaude) endFixedLocked() bool {
	return a.end != "" || a.fixedEnd != nil && a.fixedEnd() != ""
}

// establishEnd runs under outputMu, before the process is asked to stop.
func (a *steeringClaude) establishEnd(end string, cost *string, p *unconfined.ClaudeProcess) {
	if a.end != "" {
		return
	}
	if a.fixedEnd != nil {
		if fixed := a.fixedEnd(); fixed != "" {
			end, cost = fixed, nil
		}
	}
	a.end = end
	if a.parser != nil {
		a.parser.FixEnd(end)
	}
	if a.options.End != nil {
		a.options.End(end, cost)
	}
	close(a.ended)
	p.Stop()
}

func (a *steeringClaude) Stop() error {
	a.mu.Lock()
	p, cleanup := a.process, a.cleanup
	if p == nil {
		defer a.mu.Unlock()
		if a.trial != nil {
			if err := a.trial.Remove(); err != nil {
				return &steeringEngineFault{err}
			}
			a.trial = nil
		}
		if cleanup != nil {
			return cleanup.resultErr
		}
		return nil
	}
	select {
	case <-cleanup.request:
	default:
		close(cleanup.request)
	}
	a.mu.Unlock()
	p.Stop()
	timer := time.NewTimer(a.stopBound)
	defer timer.Stop()
	select {
	case <-cleanup.done:
		return cleanup.err
	case <-timer.C:
		return &agent.StopError{Cause: errors.New("claude code stop bound reached")}
	}
}

func (a *steeringClaude) cleanupProcess(p *unconfined.ClaudeProcess, result unconfined.ClaudeResult) error {
	var processErr error
	if result.Err != nil {
		processErr = &steeringEngineFault{result.Err}
	}
	if result.GroupMayBeRunning {
		return errors.Join(processErr, &agent.StopError{Cause: errors.New("claude code group may still be running")})
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.process != p {
		return processErr
	}
	cleanupErr := processErr
	if a.recorded {
		if err := a.workspace.ForgetGroup(p.PID); err != nil {
			cleanupErr = errors.Join(cleanupErr, &steeringEngineFault{err})
		} else {
			a.recorded = false
		}
	}
	if a.trial != nil {
		if err := a.trial.Remove(); err != nil {
			cleanupErr = errors.Join(cleanupErr, &steeringEngineFault{err})
		} else {
			a.trial = nil
		}
	}
	if !a.recorded && a.trial == nil {
		a.process = nil
	}
	return cleanupErr
}

// claudeLaunchRow combines the evidence in LS30 order, before cleanup can cause
// an exit of its own. ProcessExited also observes an exit not yet reaped.
func claudeLaunchRow(ctx context.Context, p *unconfined.ClaudeProcess, rows []string) (string, error) {
	if errors.Is(ctx.Err(), context.Canceled) {
		rows = append(rows, "launch_interrupted")
	}
	if p != nil {
		exited, err := throwaway.ProcessExited(p.PID)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return "", &steeringEngineFault{err}
		}
		if exited || errors.Is(err, os.ErrNotExist) {
			rows = append(rows, "launch_agent")
		}
	}
	row, _, err := steering.DecideLaunch(rows, nil)
	return row, err
}

func (a *steeringClaude) Launch(ctx context.Context, o agent.LaunchOptions) (report agent.SessionReport, err error) {
	a.mu.Lock()
	if a.process != nil || a.trial != nil {
		a.mu.Unlock()
		return report, &steeringEngineFault{errors.New("claude code launch already active")}
	}
	a.mu.Unlock()
	a.outputMu.Lock()
	a.options, a.parser, a.end = o, nil, ""
	a.outputMu.Unlock()
	fail := func(row string, step int, cause error) error {
		a.mu.Lock()
		process := a.process
		a.mu.Unlock()
		chosen, choiceErr := claudeLaunchRow(ctx, process, []string{row})
		if choiceErr != nil {
			return choiceErr
		}
		if chosen == "launch_agent" || chosen == "launch_interrupted" {
			step = 5
		}
		launch, prompt := o.Launch, o.Prompt
		row = chosen
		return &agent.LaunchFailure{Launch: &launch, Prompt: &prompt, Row: row, Step: step, Cause: cause}
	}
	var diagnosticMu sync.Mutex
	var diagnosticTail []byte
	defer func() {
		if err != nil {
			a.mu.Lock()
			p := a.process
			a.mu.Unlock()
			err = errors.Join(err, a.Stop())
			if p != nil {
				select {
				case <-a.processDone:
					diagnosticMu.Lock()
					tail := bytes.Clone(diagnosticTail)
					diagnosticMu.Unlock()
					if len(tail) != 0 {
						masked, _ := livemask.MaskArtifact(string(tail), livemask.NewClaudeCredential(a.credential))
						masked = masked[max(0, len(masked)-4096):]
						var failure *agent.LaunchFailure
						if errors.As(err, &failure) {
							failure.Cause = fmt.Errorf("%w; claude code stderr: %s", failure.Cause, masked)
						} else {
							err = fmt.Errorf("%w; claude code stderr: %s", err, masked)
						}
					}
				default:
				}
			}
		}
	}()
	arguments := a.arguments
	if len(arguments) == 1 && arguments[0] == "__pql_gateway" {
		arguments = append(append([]string(nil), arguments...), "--socket", o.Socket, "--token", o.Token, "--build", o.BuildID, "--frame-bytes", strconv.FormatUint(uint64(o.FrameBytes), 10), "--credential-env", a.credentialEnv)
	}
	configuration, err := steering.MCPConfig(a.command, arguments)
	if err != nil {
		return report, &steeringEngineFault{err}
	}
	trial, err := a.workspace.ClaudeTrial(fmt.Sprintf("claude-trial-%d", o.Launch), configuration)
	if err != nil {
		return report, &steeringEngineFault{err}
	}
	a.mu.Lock()
	a.trial = trial
	a.mu.Unlock()
	entry, err := throwaway.CheckClaudeAncestors(trial.Work)
	if err != nil {
		return report, fail("launch_agent", 5, fmt.Errorf("instruction ancestry refused: %w", err))
	}
	if entry != "" {
		return report, fail("launch_agent", 5, errors.New("instruction ancestry refused"))
	}
	sum, err := throwaway.DigestClaude(a.copy.Path)
	if err != nil {
		return report, fail("launch_agent", 5, fmt.Errorf("claude code copy digest: %w", err))
	}
	if hex.EncodeToString(sum[:]) != a.copy.Digest {
		return report, fail("launch_agent", 5, errors.New("claude code copy changed"))
	}
	args, err := steering.LaunchArguments(trial.MCPConfig, a.model)
	if err != nil {
		return report, &steeringEngineFault{err}
	}
	environment, err := steering.LaunchEnvironment(trial.Home, trial.Config, a.credential)
	if err != nil {
		return report, &steeringEngineFault{err}
	}
	if err := a.workspace.PrepareStart(); err != nil {
		return report, &steeringEngineFault{err}
	}
	var credentialSeen, launchComplete, claudeSeen atomic.Bool
	var replyMu sync.Mutex
	var active bool
	var reply []byte
	var stderrSuffix []byte
	var retainCredentialLine bool
	var streamBytes uint64
	ready := make(chan struct{}, 1)
	notifyReady := func() {
		select {
		case ready <- struct{}{}:
		default:
		}
	}
	process, err := unconfined.StartClaude(unconfined.ClaudeOptions{
		Path: a.copy.Path, Directory: trial.Work, Args: args, Environment: environment,
		StderrLimit: 1048576, ScanOverlap: a.overlap, PartialEnding: a.partialEnding, LineLimit: steering.StreamMaxBytes + 1,
		Scan: func(raw []byte) bool {
			seen := a.scan(string(raw))
			if seen {
				claudeSeen.Store(true)
			}
			return seen
		},
		Chunk: func(channel string, raw []byte) {
			if channel == "stderr" {
				diagnosticMu.Lock()
				diagnosticTail = append(diagnosticTail, raw...)
				diagnosticTail = bytes.Clone(diagnosticTail[max(0, len(diagnosticTail)-4096-a.overlap):])
				diagnosticMu.Unlock()
				a.outputMu.Lock()
				defer a.outputMu.Unlock()
				if a.streamObserve != nil && !a.endFixedLocked() {
					a.streamObserve("stderr", raw)
				}
				if o.Observe != nil {
					// Preserve matches spanning stderr line endings, which Scan splits.
					window := append(stderrSuffix, raw...)
					o.Observe(raw)
					if a.claudeCredential(string(window)) && a.credentialFound != nil {
						a.credentialFound()
					}
					stderrSuffix = bytes.Clone(window[max(0, len(window)-a.overlap):])
				}
			}
		},
		Found: func(channel string) {
			credentialSeen.Store(true)
			if launchComplete.Load() && claudeSeen.Load() {
				a.outputMu.Lock()
				retainCredentialLine = retainCredentialLine || channel == "stdout" && !a.endFixedLocked()
				if a.credentialFound != nil {
					a.credentialFound()
				}
				a.outputMu.Unlock()
			}
			notifyReady()
		},
		Partial: func(count int) {
			a.outputMu.Lock()
			defer a.outputMu.Unlock()
			if a.parser == nil || a.endFixedLocked() || uint64(count) <= steering.StreamMaxBytes-streamBytes {
				return
			}
			line := a.parser.Line(nil, uint64(count))
			if line.End == "" {
				return
			}
			if line.Stop != "" && a.streamStop != nil {
				a.streamStop(line.Stop)
			}
			a.mu.Lock()
			p := a.process
			a.mu.Unlock()
			if p != nil {
				a.establishEnd(line.End, nil, p)
			}
		},
		Line: func(raw []byte, count int) {
			a.outputMu.Lock()
			defer a.outputMu.Unlock()
			if a.streamObserve != nil && (!a.endFixedLocked() || retainCredentialLine) {
				a.streamObserve("stdout", raw)
			}
			retainCredentialLine = false
			if o.Observe != nil {
				o.Observe(raw)
			}

			if a.endFixedLocked() {
				return
			}
			if a.parser != nil {
				if a.fixedEnd != nil {
					if end := a.fixedEnd(); end != "" {
						a.parser.FixEnd(end)
						return
					}
				}
				streamBytes += uint64(count)
				line := a.parser.Line(bytes.TrimSuffix(bytes.TrimSuffix(raw, []byte("\n")), []byte("\r")), uint64(count))
				if line.Stop != "" && line.End == "harness_stop" && a.streamStop != nil {
					a.streamStop(line.Stop)
				}
				if line.End != "" {
					a.mu.Lock()
					p := a.process
					a.mu.Unlock()
					if p != nil {
						a.establishEnd(line.End, line.Cost, p)
					}
				}
				if line.Stop != "" && line.End != "harness_stop" && a.streamStop != nil {
					a.streamStop(line.Stop)
				}
				return
			}
			var kind struct{ Type string }
			if json.Unmarshal(raw, &kind) != nil || kind.Type != "control_response" {
				return
			}
			replyMu.Lock()
			if active && reply == nil {
				reply = raw
				notifyReady()
			}
			replyMu.Unlock()
		},
	})
	if err != nil {
		return report, fail("launch_agent", 5, fmt.Errorf("claude code start failed: %w", err))
	}
	started := time.Now()
	launchCtx, cancel := context.WithDeadline(ctx, started.Add(30*time.Second))
	defer cancel()
	a.mu.Lock()
	done := make(chan struct{})
	cleanup := &claudeCleanup{request: make(chan struct{}), done: make(chan struct{})}
	a.cleanup = cleanup
	a.processDone = done
	a.process = process
	a.processPID = process.PID
	a.mu.Unlock()
	go a.waitProcess(process, process.Wait, done, cleanup)
	start, recordErr := process.StartTime, process.StartErr
	if recordErr == nil {
		recordErr = a.workspace.RecordGroup(throwaway.Process{PID: process.PID, StartTime: start})
	}
	if errors.Is(recordErr, os.ErrNotExist) {
		return report, fail("launch_agent", 5, errors.New("claude code exited before process record"))
	}
	if recordErr != nil {
		return report, &steeringEngineFault{errors.New("record Claude Code process group failed")}
	}
	a.mu.Lock()
	a.recorded = true
	a.mu.Unlock()
	if o.Started != nil {
		if err := o.Started(process.PID, start); err != nil {
			return report, &steeringEngineFault{err}
		}
	}
	finish := func(helper, isolation bool, step int, cause error) error {
		if drainErr := process.Drain(); drainErr != nil {
			isolation = true
		}
		rows := []string{}
		if helper {
			rows = append(rows, "launch_helper")
		}
		if isolation || credentialSeen.Load() || launchCtx.Err() != nil && !helper {
			rows = append(rows, "launch_isolation")
		}
		row, rowErr := claudeLaunchRow(launchCtx, process, rows)
		if rowErr != nil {
			return rowErr
		}
		if row == "" {
			return nil
		}
		if row == "launch_agent" || row == "launch_interrupted" {
			step = 5
		}
		return fail(row, step, cause)
	}
	select {
	case <-o.Hello:
	case <-done:
		return report, fail("launch_agent", 5, errors.New("claude code exited before helper hello"))
	case <-launchCtx.Done():
		return report, finish(true, false, 6, errors.New("helper hello bound reached"))
	}
	request := func(subtype string) (strictjson.Object, error) {
		token, e := liveToken()
		if e != nil {
			return nil, &steeringEngineFault{e}
		}
		id := "pql-" + token
		wire, e := steering.ControlRequest(id, subtype)
		if e != nil {
			return nil, &steeringEngineFault{e}
		}
		replyMu.Lock()
		active, reply = true, nil
		replyMu.Unlock()
		defer func() { replyMu.Lock(); active = false; reply = nil; replyMu.Unlock() }()
		if e = process.Input.SetWriteDeadline(deadlineOf(launchCtx)); e != nil {
			return nil, e
		}
		if a.controlObserve != nil {
			a.controlObserve(id, subtype)
		}
		if _, e = process.Input.Write(wire); e != nil {
			return nil, errors.New("control request write failed")
		}
		for {
			replyMu.Lock()
			raw := reply
			replyMu.Unlock()
			if raw != nil {
				return steering.ControlReply(raw, id)
			}
			if credentialSeen.Load() {
				return nil, errors.New("launch output refused")
			}
			select {
			case <-ready:
			case <-done:
				return nil, errors.New("claude code exited during control exchange")
			case <-launchCtx.Done():
				return nil, errors.New("control reply bound reached")
			}
		}
	}
	requestFailure := func(e error) error {
		if isSteeringEngineFault(e) {
			return e
		}
		return finish(false, true, 8, e)
	}
	initialize, e := request("initialize")
	if e != nil {
		return report, requestFailure(e)
	}
	var status strictjson.Object
	for {
		status, e = request("mcp_status")
		if e != nil {
			break
		}
		state, ok := steering.MCPServiceStatus(status)
		if ok && (state == "connected" || state == "failed") {
			break
		}
		timer := time.NewTimer(250 * time.Millisecond)
		select {
		case <-timer.C:
		case <-done:
			e = errors.New("claude code exited during status polling")
		case <-launchCtx.Done():
			e = errors.New("connection bound reached")
		}
		timer.Stop()
		if e != nil {
			break
		}
	}
	if e != nil {
		return report, requestFailure(e)
	}
	if state, _ := steering.MCPServiceStatus(status); state == "failed" {
		return report, finish(false, true, 8, errors.New("service connection failed"))
	}
	usage, e := request("get_context_usage")
	if e != nil {
		return report, requestFailure(e)
	}
	for _, row := range steering.IsolationProof(initialize, status, usage, o.Served, o.Instructions) {
		if !row.Held {
			return report, finish(false, true, 8, errors.New("isolation proof failed"))
		}
	}
	report.Sampling = json.RawMessage("null")
	for _, model := range liveArray(initialize["models"]) {
		report.Models = append(report.Models, liveString(liveObject(model)["resolvedModel"]))
	}
	report.OutputStyle, report.PermissionMode = "default", "default"
	report.Tools = append([]string(nil), o.Served...)
	report.Servers = []agent.Server{{Name: "service", Status: "connected", Tools: append([]string(nil), o.Served...)}}
	launchComplete.Store(true)
	err = finish(false, false, 8, errors.New("claude code launch evidence refused"))
	return report, err
}

func deadlineOf(ctx context.Context) time.Time { deadline, _ := ctx.Deadline(); return deadline }

// clearCallbacks waits for any reader using the callbacks before clearing them.
func (a *steeringClaude) clearCallbacks(clear func()) {
	a.outputMu.Lock()
	defer a.outputMu.Unlock()
	clear()
}

func (a *steeringClaude) waitProcess(process *unconfined.ClaudeProcess, wait func() unconfined.ClaudeResult, done chan struct{}, cleanup *claudeCleanup) {
	result := wait()
	if result.Err != nil {
		cleanup.resultErr = &steeringEngineFault{result.Err}
	}
	close(done)
	<-cleanup.request
	cleanup.err = a.cleanupProcess(process, result)
	close(cleanup.done)
}
