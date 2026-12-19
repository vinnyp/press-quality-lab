package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const steeringHelperExitWait = 5 * time.Second

// errSteeringFaultHeld marks a launch check that found an engine fault already held.
var errSteeringFaultHeld = errors.New("engine fault held")

const steeringFraming = "The request below comes from a user of this service. Use the tools available in this session to handle it."

type steeringArrival struct {
	Channel, Text string
	Order         uint64
	Bytes         uint64
}

// steeringTrial holds collection evidence only. The steering package derives
// observation members; the judge decides prompt verdicts.
type steeringTrial struct {
	Arrivals     []steeringArrival
	Session      agent.SessionReport
	Observations agent.Observations
	Journal      []gateway.CallRecord
	Exchanges    []relaywire.Exchange
	Refusals     []relaywire.Refusal
	ReportOrder  []bool // true for a refusal, false for an exchange
	Snapshot     steering.TrialSnapshot
	LateReports  int
}

type steeringTrialOptions struct {
	HelperCloseWait func(time.Duration) (<-chan time.Time, func())
	WatchCauses     func(func(string)) func()
	RelayEnded      func() bool
	RelayError      func() error
	Gateway         steeringGatewayOptions
	Launch          agent.LaunchOptions
	Prompt          strictjson.Object
	Steering, Live  strictjson.Object
	// Reports returns this trial's segment after the close report barrier.
	BeforeAgent         func(*steeringGateway) error
	BeforeSend          func(agent.SessionReport) error
	StorePromptSent     func() error
	CredentialSeen      func(string) bool
	BeforePromptReports func(string) ([]relaywire.Exchange, []relaywire.Refusal, []bool)
	ReportBarrier       func(context.Context, string) error
	WatchReports        func(string, func([]relaywire.Exchange, []relaywire.Refusal)) func()
	Reports             func(string) ([]relaywire.Exchange, []relaywire.Refusal, []bool)
}

// runSteeringTrial starts a fresh subject and relay segment, then serves one agent.
// Steering, Live and Prompt are sections of the validated subject file.
func runSteeringTrial(ctx context.Context, a agent.Agent, o steeringTrialOptions) (trial steeringTrial, err error) {
	var promptSent atomic.Bool
	var tearingDown atomic.Bool
	log := steering.NewTrialLog()
	var observeMu sync.Mutex
	if live, ok := a.(*steeringClaude); ok {
		live.fixedEnd = func() string { return log.Snapshot().End }
		defer live.clearCallbacks(func() { live.fixedEnd = nil })
		var stderr string
		live.streamObserve = func(channel string, raw []byte) {
			observeMu.Lock()
			defer observeMu.Unlock()
			if channel == "stderr" {
				stderr += string(raw)
				for {
					line, rest, found := strings.Cut(stderr, "\n")
					if !found {
						break
					}
					trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: channel, Text: strings.TrimSuffix(line, "\r")})
					stderr = rest
				}
			} else {
				trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: channel, Text: strings.TrimSuffix(strings.TrimSuffix(string(raw), "\n"), "\r"), Bytes: uint64(len(raw))})
			}
		}
		defer live.clearCallbacks(func() {
			observeMu.Lock()
			defer observeMu.Unlock()
			if stderr != "" {
				trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: "stderr", Text: stderr})
			}
			live.streamObserve = nil
		})
	}
	journalOrder := uint64(1)
	var observationErr error
	engineStop := make(chan struct{})
	var engineStopOnce sync.Once
	observeErrorLocked := func(e error) {
		observationErr = errors.Join(observationErr, e)
		if promptSent.Load() && isSteeringEngineFault(e) {
			engineStopOnce.Do(func() { close(engineStop) })
		}
	}
	var directModelService bool
	var launchRows []string
	var helperClosedBeforePrompt, agentLaunchFailed bool
	launchStep := 2
	agentEnded := make(chan struct{})
	var endOnce sync.Once
	launchFaultRow := func() string {
		switch launchStep {
		case 2:
			return "launch_relay"
		case 3:
			return "launch_subject"
		default:
			return "launch_helper"
		}
	}
	launchFailure := func(row string, step int, cause error) *agent.LaunchFailure {
		launch, prompt := o.Launch.Launch, o.Launch.Prompt
		return &agent.LaunchFailure{Launch: &launch, Prompt: &prompt, Row: row, Step: step, Cause: cause, Cost: trial.Session.Cost}
	}
	holdRelayFaultLocked := func() bool {
		if o.RelayError == nil {
			return false
		}
		relayErr := o.RelayError()
		if !isSteeringEngineFault(relayErr) {
			return false
		}
		if !errors.Is(observationErr, relayErr) {
			observeErrorLocked(relayErr)
		}
		return true
	}
	reportEvidenceLocked := func(row string) {
		if promptSent.Load() && ctx.Err() != nil && log.Snapshot().End == "" {
			if e := log.ReportEvidence("operator_interrupt"); e != nil {
				observeErrorLocked(&steeringEngineFault{e})
			}
		}
		if e := log.ReportEvidence(row); errors.Is(e, steering.ErrBeforePrompt) {
			switch row {
			case "operator_interrupt":
				launchRows = append(launchRows, "launch_interrupted")
			case "relay_failure":
				launchRows = append(launchRows, "launch_relay")
			case "request_bound":
				// The launch record has no value of its own for a request bound.
				launchRows = append(launchRows, "launch_helper")
				observeErrorLocked(errors.New("grade's request bound was reached before the prompt"))
			case "gateway_failure":
				launchRows = append(launchRows, launchFaultRow())
			case "claude_credential_seen":
				launchRows = append(launchRows, "launch_isolation")
			case "api_retry":
				// Retry evidence only applies after the prompt.
			default:
				observeErrorLocked(&steeringEngineFault{fmt.Errorf("trial evidence %q before prompt has no launch row", row)})
			}
		} else {
			if e != nil {
				observeErrorLocked(&steeringEngineFault{e})
			} else if row == "model_service" {
				directModelService = true
			}
		}
	}
	reportLocked := func(row string) {
		if !holdRelayFaultLocked() {
			reportEvidenceLocked(row)
		}
	}
	addLaunchRowsLocked := func(ended bool) {
		// Launch returns its own failed step after stopping its helper.
		// That cleanup is no independent helper failure.
		if helperClosedBeforePrompt && !agentLaunchFailed {
			launchRows = append(launchRows, "launch_helper")
		}
		if ctx.Err() != nil {
			launchRows = append(launchRows, "launch_interrupted")
		}
		if ended {
			launchRows = append(launchRows, "launch_relay")
		}
	}
	addCurrentLaunchRows := func() {
		ended := o.RelayEnded != nil && o.RelayEnded()
		if !holdRelayFaultLocked() {
			addLaunchRowsLocked(ended)
		}
	}
	report := func(row string) {
		observeMu.Lock()
		defer observeMu.Unlock()
		if row == "operator_interrupt" && log.Snapshot().End != "" {
			return
		}
		reportLocked(row)
	}
	// Agent, gateway and subject transport errors stop a trial without an end.
	transportFailedLocked := func() {
		if log.Snapshot().End == "" && !isSteeringEngineFault(observationErr) {
			if ctx.Err() != nil {
				// Cancellation closes transports too; its row owns that stop.
				reportLocked("operator_interrupt")
			} else {
				reportLocked("gateway_failure")
			}
		}
	}
	// Once evidence has stopped the trial, a serve failure is no row of its own:
	// pql broke the exchange, and the row could outrank the cause.
	serveFailed := func(serveErr error) {
		observeMu.Lock()
		defer observeMu.Unlock()
		serveErr = steeringInvocationError(serveErr)
		if isSteeringEngineFault(serveErr) {
			observeErrorLocked(serveErr)
			return
		}
		if isSteeringEngineFault(observationErr) {
			return
		}
		select {
		case <-log.Stop():
			return
		default:
		}
		if log.Snapshot().End != "" {
			serveErr = steeringEndedServeError(serveErr)
		} else {
			serveErr = steeringServeError(serveErr)
		}
		if serveErr != nil {
			reportLocked("gateway_failure")
		}
	}
	endLocked := func(end string, cost *string) {
		if promptSent.Load() && ctx.Err() != nil && log.Snapshot().End == "" {
			reportLocked("operator_interrupt")
		}
		if endErr := log.AgentEnd(end, cost); endErr != nil {
			observeErrorLocked(&steeringEngineFault{endErr})
		} else {
			endOnce.Do(func() { close(agentEnded) })
		}
	}
	if live, ok := a.(*steeringClaude); ok {
		live.credentialFound = func() { report("claude_credential_seen") }
		live.streamStop = report
		defer live.clearCallbacks(func() { live.credentialFound, live.streamStop = nil, nil })
	}
	o.Launch.End = func(end string, cost *string) { observeMu.Lock(); defer observeMu.Unlock(); endLocked(end, cost) }
	var unwatch func()
	finishStop, stopped := make(chan struct{}), make(chan struct{})
	var stopErr error
	stopAgent := func() error {
		stopErr := a.Stop()
		var uncertain *agent.StopError
		if errors.As(stopErr, &uncertain) {
			return &steeringEngineFault{stopErr}
		}
		return stopErr
	}
	go func() {
		defer close(stopped)
		select {
		case <-log.Stop():
		case <-engineStop:
		case <-finishStop:
			select {
			case <-log.Stop():
			case <-engineStop:
			default:
				return
			}
		}
		if a != nil {
			stopErr = stopAgent()
		}
	}()
	defer func() {
		if unwatch != nil {
			unwatch()
		}
		close(finishStop)
		<-stopped
		observeMu.Lock()
		defer observeMu.Unlock()
		ended := o.RelayEnded != nil && o.RelayEnded()
		relayFaultHeld := holdRelayFaultLocked()
		if ended && promptSent.Load() && !relayFaultHeld && !isSteeringEngineFault(observationErr) {
			reportEvidenceLocked("relay_failure")
		}
		err = steeringJoinUnseen(errors.Join(err, stopErr), observationErr)
		trial.Snapshot = log.Snapshot()
		if trial.Snapshot.End == "harness_stop" || trial.Snapshot.End == "interrupt" {
			supported := false
			for _, evidence := range trial.Snapshot.Evidence {
				if trial.Snapshot.End == "interrupt" {
					supported = supported || evidence.Row == "operator_interrupt"
				} else {
					// LS30: model_service from api_retry keeps the agent's end.
					supported = supported || (!evidence.AfterEnd || slices.Contains(trial.Observations.Evidence, evidence.Row)) && (evidence.Row != "model_service" || directModelService)
				}
			}
			if !supported {
				err = errors.Join(err, &steeringEngineFault{fmt.Errorf("trial end %q has no supporting evidence row", trial.Snapshot.End)})
			}
		}
		if trial.Snapshot.End == "" {
			if isSteeringEngineFault(err) {
				return
			}
			if !relayFaultHeld {
				addLaunchRowsLocked(ended)
			}
			var failed *agent.LaunchFailure
			if errors.As(err, &failed) {
				launchRows = append(launchRows, failed.Row)
			}
			row, _, decideErr := steering.DecideLaunch(launchRows, nil)
			if decideErr != nil {
				err = errors.Join(err, decideErr)
				return
			}
			if row != "" {
				cost := trial.Session.Cost
				if failed != nil && failed.Cost != nil {
					cost = failed.Cost
				}
				// The launch record requires null cost for launch_interrupted.
				if row == "launch_interrupted" {
					cost = nil
				}
				step := 0
				if failed != nil && row == failed.Row {
					step = failed.Step
				}
				failed = launchFailure(row, step, err)
				failed.Cost = cost
				err = failed
			}
		}
	}()
	if o.WatchCauses != nil {
		defer o.WatchCauses(report)()
	}
	interrupted := make(chan struct{})
	cancelInterrupt := context.AfterFunc(ctx, func() { report("operator_interrupt"); close(interrupted) })
	defer func() {
		if !cancelInterrupt() {
			<-interrupted
		}
	}()
	// Forwarded is the run's frozen selection; only exchange bounds are read here.
	o.Gateway.ToolCalls = map[string]int{}
	mcpSection := liveObject(o.Live["mcp"])
	for _, value := range liveArray(mcpSection["tools"]) {
		tool := liveObject(value)
		name := liveString(tool["name"])
		if _, allowed := o.Gateway.Server.Forwarded[name]; !allowed {
			continue
		}
		if calls, ok := tool["calls"].(strictjson.Object); ok {
			o.Gateway.ToolCalls[name] = liveNumber(calls["max"])
		}
	}
	openReady := o.Gateway.Relay.OpenReady
	relayFailed := false
	o.Gateway.Relay.OpenReady = func(frame relaywire.Open) error {
		openErr := openReady(frame)
		if openErr != nil {
			relayFailed = true
		} else if frame.Lifetime {
			observeMu.Lock()
			defer observeMu.Unlock()
			addCurrentLaunchRows()
			if isSteeringEngineFault(observationErr) {
				return &steeringOpenedLifetimeError{observationErr}
			}
			row, _, decideErr := steering.DecideLaunch(launchRows, nil)
			if decideErr != nil {
				return &steeringOpenedLifetimeError{decideErr}
			}
			if row != "" {
				return &steeringOpenedLifetimeError{launchFailure(row, 2, errors.New("launch evidence reported before subject start: "+row))}
			}
			launchStep = 3
		}
		return openErr
	}
	o.Gateway.AcceptOpenedCall = log.AcceptOpenedCall
	o.Gateway.Server.OnArrival = func(name string, arguments json.RawMessage) bool {
		if drainer, ok := a.(agent.OutputDrainer); ok {
			if drainErr := drainer.Drain(); drainErr != nil {
				observeMu.Lock()
				observeErrorLocked(&steeringEngineFault{drainErr})
				observeMu.Unlock()
				return false
			}
		}
		observeMu.Lock()
		defer observeMu.Unlock()
		if promptSent.Load() && !log.AcceptCall() {
			return false
		}
		seen, scanErr := steeringJSONCredential(arguments, o.CredentialSeen)
		if scanErr != nil {
			observeErrorLocked(&steeringEngineFault{scanErr})
			return false
		}
		if seen || o.CredentialSeen != nil && o.CredentialSeen(name) {
			reportLocked("claude_credential_seen")
			return false
		}
		if !promptSent.Load() {
			reportLocked("gateway_failure")
			return false
		}
		accepted := log.AcceptCall()
		trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: "journal", Order: journalOrder})
		journalOrder++
		return accepted
	}
	o.Gateway.Server.OnComplete = func(call gateway.CallRecord) bool {
		observeMu.Lock()
		defer observeMu.Unlock()
		seen, scanErr := steeringCallCredential(call, o.CredentialSeen)
		if scanErr != nil {
			observeErrorLocked(&steeringEngineFault{scanErr})
			return false
		}
		if seen {
			reportLocked("claude_credential_seen")
			return false
		}
		return log.AcceptCall()
	}
	server, err := startSteeringGateway(o.Gateway)
	if err != nil {
		if isSteeringEngineFault(err) {
			return trial, err
		}
		if relayFailed {
			return trial, launchFailure("launch_relay", 2, err)
		}
		var subject *gateway.SubjectStartError
		if errors.As(err, &subject) {
			return trial, launchFailure("launch_subject", 3, err)
		}
		return trial, err
	}
	closedOnCancel := make(chan error, 1)
	cancelClose := context.AfterFunc(ctx, func() {
		closedOnCancel <- steeringCloseAfterInterrupt(interrupted, server.Server.Close)
	})
	defer func() {
		if !cancelClose() {
			closeErr := <-closedOnCancel
			err = errors.Join(err, closeErr)
		}
	}()
	defer func() {
		closeErr := steeringInvocationError(server.Close())
		var invocationFault *relaywire.InvocationFault
		if promptSent.Load() && !isSteeringEngineFault(closeErr) && errors.As(closeErr, &invocationFault) {
			if invocationFault.Cause == "recording_bound" {
				report("request_bound")
			} else {
				serveFailed(closeErr)
			}
		}
		if o.RelayEnded != nil && o.RelayEnded() && promptSent.Load() {
			report("relay_failure")
		}
		var failure *agent.LaunchFailure
		if errors.As(err, &failure) {
			failure.Cause = errors.Join(failure.Cause, closeErr)
			err = failure
		} else {
			err = errors.Join(err, closeErr)
		}
		if o.CredentialSeen != nil {
			for _, raw := range server.StoredOutput() {
				if o.CredentialSeen(string(raw)) {
					report("claude_credential_seen")
					break
				}
			}
		}
		trial.Journal = server.CallJournal()
		if o.Reports != nil {
			trial.Exchanges, trial.Refusals, trial.ReportOrder = o.Reports(server.lifetime.Segment)
			if o.CredentialSeen != nil {
				seen, scanErr := steeringReportCredential(trial.Exchanges, trial.Refusals, o.CredentialSeen)
				if scanErr != nil {
					if promptSent.Load() {
						report("gateway_failure")
					}
					err = errors.Join(err, scanErr)
				}
				if seen {
					report("claude_credential_seen")
				}
			}
		}
	}()
	if o.BeforeAgent != nil {
		if err = o.BeforeAgent(server); err != nil {
			return trial, err
		}
	}
	// LS24 runs each step in order; held launch evidence stops the launch
	// before a later step can start the agent or incur its reported cost.
	checkLaunchRows := func() error {
		observeMu.Lock()
		defer observeMu.Unlock()
		// The second check, before Claude Code starts, also catches a relay
		// engine fault; the first skips listener setup, the second Claude Code's start.
		addCurrentLaunchRows()
		if isSteeringEngineFault(observationErr) {
			return errSteeringFaultHeld
		}
		row, _, decideErr := steering.DecideLaunch(launchRows, nil)
		if decideErr != nil {
			return decideErr
		}
		if row != "" {
			return launchFailure(row, 0, errors.New("launch evidence reported before agent start: "+row))
		}
		return nil
	}
	if err = checkLaunchRows(); err != nil {
		if errors.Is(err, errSteeringFaultHeld) {
			err = nil // The observation defer returns the fault once.
		}
		return trial, err
	}
	observeMu.Lock()
	launchStep = 4
	observeMu.Unlock()
	var credentialBefore atomic.Bool
	observeCredentialLocked := func(scan func() (bool, error)) {
		seen, scanErr := scan()
		observeErrorLocked(scanErr)
		if scanErr != nil && promptSent.Load() && !isSteeringEngineFault(scanErr) {
			reportLocked("gateway_failure")
		}
		if seen && !promptSent.Load() {
			credentialBefore.Store(true)
		}
		if seen {
			reportLocked("claude_credential_seen")
		}
	}
	observe := o.Launch.Observe
	o.Launch.Observe = func(raw []byte) {
		if o.CredentialSeen != nil {
			observeMu.Lock()
			observeCredentialLocked(func() (bool, error) { return o.CredentialSeen(string(raw)), nil })
			observeMu.Unlock()
		}
		if observe != nil {
			observe(raw)
		}
	}
	if o.WatchReports != nil {
		unwatch = o.WatchReports(server.lifetime.Segment, func(xs []relaywire.Exchange, rs []relaywire.Refusal) {
			observeMu.Lock()
			defer observeMu.Unlock()
			if log.Snapshot().End != "" {
				trial.LateReports += len(xs) + len(rs)
			}
			if o.CredentialSeen != nil {
				observeCredentialLocked(func() (bool, error) {
					return steeringReportCredential(xs, rs, o.CredentialSeen)
				})
			}
		})
	}
	token, err := liveToken()
	if err != nil {
		return trial, err
	}
	o.Gateway.Server.Masker.AddValue(token)
	listener, err := gateway.Listen("", gateway.Config{Token: token, BuildID: o.Launch.BuildID, Version: 1, FrameBytes: o.Gateway.Server.FrameBytes, AcceptTimeout: 30 * time.Second, HelloTimeout: 30 * time.Second, OnReconnect: steeringReconnect(report)})
	if err != nil {
		return trial, err
	}
	var connection net.Conn
	accepted := make(chan struct{})
	hello := make(chan struct{})
	done := make(chan error, 1)
	monitor := make(chan struct{})
	var reconnectErr error
	deadline := time.Now().Add(30 * time.Second)
	refuse := func(err error) { fmt.Fprintln(os.Stderr, err) }
	go func() {
		c, acceptErr := listener.AcceptUntil(deadline, refuse)
		connection = c
		close(accepted)
		if acceptErr != nil {
			done <- acceptErr
			close(monitor)
			return
		}
		close(hello)
		go func() {
			serveErr := server.Serve("connection_1", c)
			// An engine fault is no evidence of a lost helper. Record launch closure
			// under the same lock as the prompt mark.
			// After the prompt, the helper may be closing as its agent exits.
			observeMu.Lock()
			waitForEnd := false
			// Where Serve returns is where the order is known: a loss with an end
			// already fixed is teardown, a loss before it is the trial's failure (E-6).
			lostAfterEnd := log.Snapshot().End != ""
			// Policy withholding ends Serve without a helper disconnect.
			helperClosed := serveErr == nil || steeringWithoutWithheld(serveErr) != nil
			// After the prompt the body always reaches its end before teardown, so
			// the tearingDown check cannot be reached by a test.
			if helperClosed && !tearingDown.Load() && !isSteeringEngineFault(steeringInvocationError(serveErr)) && !isSteeringEngineFault(observationErr) {
				if !promptSent.Load() {
					helperClosedBeforePrompt = true
				} else {
					waitForEnd = log.Snapshot().End == "" && steeringEndedServeError(serveErr) == nil
				}
			}
			observeMu.Unlock()
			if waitForEnd {
				wait := o.HelperCloseWait
				if wait == nil {
					wait = func(d time.Duration) (<-chan time.Time, func()) {
						timer := time.NewTimer(d)
						return timer.C, func() { timer.Stop() }
					}
				}
				expired, cancelWait := wait(steeringHelperExitWait)
				select {
				case <-agentEnded:
					// E-8: the agent's own end decides the trial, so the loss is teardown.
					// Teardown also closes agentEnded, with no end fixed: read the log.
					observeMu.Lock()
					lostAfterEnd = log.Snapshot().End != ""
					observeMu.Unlock()
				case <-log.Stop():
				case <-engineStop:
				case <-ctx.Done():
					observeMu.Lock()
					transportFailedLocked()
					observeMu.Unlock()
				case <-expired:
					observeMu.Lock()
					transportFailedLocked()
					observeMu.Unlock()
				}
				cancelWait()
			}
			if serveErr != nil && (promptSent.Load() || !tearingDown.Load()) {
				serveFailed(serveErr)
			}
			if isSteeringEngineFault(steeringInvocationError(serveErr)) {
				// serveFailed owns this fault through observationErr.
				serveErr = nil
			}
			if lostAfterEnd {
				serveErr = steeringEndedServeError(serveErr)
			} else {
				serveErr = steeringServeError(serveErr)
			}
			done <- errors.Join(serveErr, steeringCloseErrors(c.Close()))
		}()
		_, monitorErr := listener.AcceptUntil(time.Time{}, refuse)
		var reconnect *gateway.HarnessError
		if errors.As(monitorErr, &reconnect) {
			reconnectErr = errors.Join(monitorErr, c.Close())
			close(monitor)
		} else {
			close(monitor)
		}
	}()
	defer func() {
		tearingDown.Store(true)
		endOnce.Do(func() { close(agentEnded) })
		stopErr := stopAgent()
		closeErr := steeringCloseErrors(listener.Close())
		<-accepted
		if connection != nil {
			closeErr = steeringCloseErrors(closeErr, connection.Close())
		}
		<-monitor
		serveErr := <-done
		err = errors.Join(err, reconnectErr)
		// The accept path sends its error unfiltered; the serve path was filtered
		// where the order is known.
		serveErr = steeringServeError(serveErr)
		if promptSent.Load() {
			serveFailed(serveErr)
		}
		err = errors.Join(err, stopErr, closeErr, serveErr)
		var failure *agent.LaunchFailure
		if errors.As(err, &failure) {
			failure.Cause = errors.Join(failure.Cause, stopErr, closeErr, serveErr)
			err = failure
		}
	}()
	o.Launch.Socket, o.Launch.Token, o.Launch.FrameBytes = listener.Path(), token, o.Gateway.Server.FrameBytes
	launchContext, cancelLaunch := context.WithDeadline(ctx, deadline)
	defer cancelLaunch()
	if err = checkLaunchRows(); err != nil {
		if errors.Is(err, errSteeringFaultHeld) {
			err = nil // The observation defer returns the fault once.
		}
		return trial, err
	}
	frozen, names, servedErr := steeringServed(server, time.Now())
	if servedErr != nil {
		return trial, &steeringEngineFault{servedErr}
	}
	var served struct {
		Instructions any `json:"instructions"`
	}
	if err = json.Unmarshal(frozen.Served, &served); err != nil {
		return trial, &steeringEngineFault{err}
	}
	o.Launch.Hello, o.Launch.Served, o.Launch.Instructions = hello, names, served.Instructions
	trial.Session, err = a.Launch(launchContext, o.Launch)
	// A plain Launch error is reported as itself and is not hidden behind launch_helper.
	agentLaunchFailed = err != nil
	if err != nil {
		return trial, err
	}
	select {
	case <-monitor:
		if reconnectErr != nil {
			return trial, launchFailure("launch_helper", 6, reconnectErr)
		}
	default:
	}
	if o.CredentialSeen != nil && steeringSessionCredential(trial.Session, o.CredentialSeen) {
		credentialBefore.Store(true)
	}
	if o.ReportBarrier != nil {
		if barrierErr := o.ReportBarrier(launchContext, server.lifetime.Segment); barrierErr != nil {
			return trial, launchFailure("launch_isolation", 8, barrierErr)
		}
	}
	if o.CredentialSeen != nil && o.BeforePromptReports != nil {
		exchanges, refusals, _ := o.BeforePromptReports(server.lifetime.Segment)
		seen, scanErr := steeringReportCredential(exchanges, refusals, o.CredentialSeen)
		if scanErr != nil {
			return trial, scanErr
		}
		if seen {
			credentialBefore.Store(true)
		}
	}
	if credentialBefore.Load() {
		return trial, launchFailure("launch_isolation", 8, errors.New("claude credential before prompt"))
	}
	observeMu.Lock()
	addCurrentLaunchRows()
	if observationErr != nil {
		observeMu.Unlock()
		return trial, nil // The observation defer returns the fault once.
	}
	if credentialBefore.Load() {
		observeMu.Unlock()
		return trial, launchFailure("launch_isolation", 8, errors.New("claude credential before prompt"))
	}
	if row, _, decideErr := steering.DecideLaunch(launchRows, nil); decideErr != nil || row != "" {
		observeMu.Unlock()
		if decideErr != nil {
			return trial, decideErr
		}
		return trial, launchFailure(row, 0, errors.Join(ctx.Err(), errors.New("launch evidence reported before prompt: "+row)))
	}
	observeMu.Unlock()
	if o.BeforeSend != nil {
		if err = o.BeforeSend(trial.Session); err != nil {
			return trial, err
		}
	}
	observeMu.Lock()
	addCurrentLaunchRows()
	if observationErr != nil {
		observeMu.Unlock()
		return trial, nil // The observation defer returns the fault once.
	}
	if row, _, decideErr := steering.DecideLaunch(launchRows, nil); decideErr != nil || row != "" {
		observeMu.Unlock()
		if decideErr != nil {
			return trial, decideErr
		}
		return trial, launchFailure(row, 0, errors.New("launch evidence reported before prompt: "+row))
	}
	if o.StorePromptSent != nil {
		if markErr := o.StorePromptSent(); markErr != nil {
			observeMu.Unlock()
			return trial, &steeringEngineFault{markErr}
		}
	}
	if markErr := log.PromptSent(); markErr != nil {
		observeMu.Unlock()
		return trial, &steeringEngineFault{markErr}
	}
	promptSent.Store(true)
	observeMu.Unlock()
	trial.Observations, err = a.Send(ctx, steeringFraming+"\n\n"+liveString(o.Prompt["text"]))
	observeMu.Lock()
	defer observeMu.Unlock()
	if isSteeringEngineFault(observationErr) || isSteeringEngineFault(err) {
		return trial, err
	}
	if err != nil && ctx.Err() != nil && log.Snapshot().End == "" {
		reportLocked("operator_interrupt")
	}
	// A synthetic model is stop evidence from the message, before the agent end.
	for _, model := range trial.Observations.Models {
		if model == "<synthetic>" {
			reportLocked("model_service")
			break
		}
	}
	var unwritten *agent.PromptWriteError
	end, cost := trial.Observations.End, trial.Observations.Cost
	if errors.As(err, &unwritten) {
		end, cost = "no_result", nil
	}
	if end == "" {
		end = "no_result"
	}
	if slices.Contains(trial.Observations.Evidence, "transcript_unclassified") {
		end = "harness_stop"
	}
	// A transport error without an agent result stops the running trial. A
	// completed result, even alongside a later error, is committed first.
	if err != nil && unwritten == nil && end != "result" && end != "turn_limit" && end != "dollar_limit" && end != "timeout" {
		if !isSteeringEngineFault(err) {
			transportFailedLocked()
		}
	}
	endLocked(end, cost)

	for _, row := range trial.Observations.Evidence {
		reportLocked(row)
	}
	if log.Snapshot().End == "no_result" {
		reportLocked("transcript_truncated")
	}

	return trial, err
}

func steeringCloseError(err error) error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var kept []error
		for _, child := range joined.Unwrap() {
			kept = append(kept, steeringCloseError(child))
		}
		return errors.Join(kept...)
	}
	if errors.Is(err, net.ErrClosed) {
		return nil
	}
	return err
}

func steeringCloseErrors(errs ...error) error {
	kept := make([]error, 0, len(errs))
	for _, err := range errs {
		kept = append(kept, steeringCloseError(err))
	}
	return errors.Join(kept...)
}

// steeringServeError removes policy withholding and ordinary connection closure,
// preserving independent failures joined with either one.
func steeringServeError(err error) error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var kept []error
		for _, child := range joined.Unwrap() {
			kept = append(kept, steeringServeError(child))
		}
		return errors.Join(kept...)
	}
	if request, ok := err.(*gateway.RequestError); ok {
		cause := steeringWithoutWithheld(request.Cause)
		if cause == nil {
			return nil
		}
		return &gateway.RequestError{Cause: cause}
	}
	var withheld *gateway.WithheldError
	if errors.As(err, &withheld) {
		if wrapped, ok := err.(interface{ Unwrap() error }); ok {
			return steeringServeError(wrapped.Unwrap())
		}
		return nil
	}
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) {
		return nil
	}
	return err
}

// steeringReconnect records the second helper before the listener closes it.
func steeringReconnect(report func(string)) func(net.Conn) {
	return func(net.Conn) { report("gateway_failure") }
}

// steeringEndedServeError removes only helper transport loss after the trial's
// end. A request failure remains evidence even if its cause resembles EOF.
func steeringEndedServeError(err error) error {
	if err == nil {
		return nil
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var kept []error
		for _, child := range joined.Unwrap() {
			kept = append(kept, steeringEndedServeError(child))
		}
		return errors.Join(kept...)
	}
	if request, ok := err.(*gateway.RequestError); ok {
		cause := steeringWithoutWithheld(request.Cause)
		if cause == nil {
			return nil
		}
		return &gateway.RequestError{Cause: cause}
	}
	if errors.Is(err, net.ErrClosed) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || errors.Is(err, syscall.EPIPE) || errors.Is(err, syscall.ECONNRESET) {
		return nil
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return steeringEndedServeError(wrapped.Unwrap())
	}
	return steeringWithoutWithheld(err)
}

// steeringWithoutWithheld removes policy withholding and keeps an error that
// holds none exactly as it is.
func steeringWithoutWithheld(err error) error {
	var withheld *gateway.WithheldError
	if !errors.As(err, &withheld) {
		return err
	}
	if joined, ok := err.(interface{ Unwrap() []error }); ok {
		var kept []error
		for _, child := range joined.Unwrap() {
			kept = append(kept, steeringWithoutWithheld(child))
		}
		return errors.Join(kept...)
	}
	if _, ok := err.(*gateway.WithheldError); ok {
		return nil
	}
	if wrapped, ok := err.(interface{ Unwrap() error }); ok {
		return steeringWithoutWithheld(wrapped.Unwrap())
	}
	return err
}

// steeringCloseAfterInterrupt orders cancellation evidence before subject teardown.
func steeringCloseAfterInterrupt(interrupted <-chan struct{}, closeSubject func() error) error {
	<-interrupted
	return closeSubject()
}

// An unknown close means the engine and relay disagree about an open window.
func steeringInvocationError(err error) error {
	if isSteeringEngineFault(err) {
		return err
	}
	var fault *relaywire.InvocationFault
	if errors.As(err, &fault) && fault.Cause == "unknown relay invocation" {
		return &steeringEngineFault{err}
	}
	return err
}

// steeringJoinUnseen adds held faults only when the final error lacks them.
func steeringJoinUnseen(err, held error) error {
	if held == nil || errors.Is(err, held) {
		return err
	}
	if joined, ok := held.(interface{ Unwrap() []error }); ok {
		for _, child := range joined.Unwrap() {
			err = steeringJoinUnseen(err, child)
		}
		return err
	}
	return errors.Join(err, held)
}
