package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const steeringFraming = "The request below comes from a user of this service. Use the tools available in this session to handle it."

// steeringTrial holds collection evidence only. The steering package derives
// observation members; the judge decides prompt verdicts.
type steeringTrial struct {
	Session            agent.SessionReport
	Observations       agent.Observations
	Journal            []gateway.CallRecord
	Exchanges          []relaywire.Exchange
	Refusals           []relaywire.Refusal
	ReportOrder        []bool // true for a refusal, false for an exchange
	CredentialAfterEnd bool
}

type steeringTrialOptions struct {
	Gateway        steeringGatewayOptions
	Launch         agent.LaunchOptions
	Prompt         strictjson.Object
	Steering, Live strictjson.Object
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
	failure := func(row string, step int, cause error) *agent.LaunchFailure {
		launch, prompt := o.Launch.Launch, o.Launch.Prompt
		return &agent.LaunchFailure{Launch: &launch, Prompt: &prompt, Row: row, Step: step, Cause: cause, Cost: trial.Session.Cost}
	}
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
		}
		return openErr
	}
	server, err := startSteeringGateway(o.Gateway)
	if err != nil {
		var engine *steeringEngineFault
		if errors.As(err, &engine) {
			return trial, err
		}
		if relayFailed {
			return trial, failure("launch_relay", 2, err)
		}
		var subject *gateway.SubjectStartError
		if errors.As(err, &subject) {
			return trial, failure("launch_subject", 3, err)
		}
		return trial, err
	}
	closedOnCancel := make(chan error, 1)
	cancelClose := context.AfterFunc(ctx, func() { closedOnCancel <- server.Server.Close() })
	defer func() {
		if !cancelClose() {
			err = errors.Join(err, <-closedOnCancel)
		}
	}()
	defer func() {
		closeErr := server.Close()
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
					trial.CredentialAfterEnd = !slices.Contains(trial.Observations.Evidence, "claude_credential_seen")
					trial.Observations.Evidence = append(trial.Observations.Evidence, "claude_credential_seen")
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
					err = errors.Join(err, scanErr)
				}
				if seen {
					trial.CredentialAfterEnd = trial.CredentialAfterEnd || !slices.Contains(trial.Observations.Evidence, "claude_credential_seen")
					trial.Observations.Evidence = append(trial.Observations.Evidence, "claude_credential_seen")
				}
			}
		}
	}()
	if o.BeforeAgent != nil {
		if err = o.BeforeAgent(server); err != nil {
			return trial, err
		}
	}
	var promptSent atomic.Bool
	var credentialBefore, credentialAfter atomic.Bool
	var observeMu sync.Mutex
	var observeStopErr error
	defer func() { observeMu.Lock(); defer observeMu.Unlock(); err = errors.Join(err, observeStopErr) }()
	observeCredential := func(scan func() (bool, error)) {
		observeMu.Lock()
		defer observeMu.Unlock()
		seen, scanErr := scan()
		observeStopErr = errors.Join(observeStopErr, scanErr)
		if seen || scanErr != nil {
			if promptSent.Load() {
				credentialAfter.Store(seen || credentialAfter.Load())
				observeStopErr = errors.Join(observeStopErr, a.Stop())
			} else if seen {
				credentialBefore.Store(true)
			}
		}
	}
	observe := o.Launch.Observe
	o.Launch.Observe = func(raw []byte) {
		if o.CredentialSeen != nil {
			observeCredential(func() (bool, error) { return o.CredentialSeen(string(raw)), nil })
		}
		if observe != nil {
			observe(raw)
		}
	}
	if o.WatchReports != nil && o.CredentialSeen != nil {
		unwatch := o.WatchReports(server.lifetime.Segment, func(xs []relaywire.Exchange, rs []relaywire.Refusal) {
			observeCredential(func() (bool, error) { return steeringReportCredential(xs, rs, o.CredentialSeen) })
		})
		defer unwatch()
	}
	token, err := liveToken()
	if err != nil {
		return trial, err
	}
	o.Gateway.Server.Masker.AddValue(token)
	listener, err := gateway.Listen("", gateway.Config{Token: token, BuildID: o.Launch.BuildID, Version: 1, FrameBytes: o.Gateway.Server.FrameBytes, AcceptTimeout: 30 * time.Second, HelloTimeout: 30 * time.Second})
	if err != nil {
		return trial, err
	}
	var connection net.Conn
	accepted := make(chan struct{})
	done := make(chan error, 1)
	monitor := make(chan struct{})
	var reconnectErr error
	var reconnectAfterPrompt bool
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
		go func() {
			serveErr := server.Serve("connection_1", c)
			if serveErr != nil {
				serveErr = errors.Join(serveErr, c.Close())
			}
			done <- serveErr
		}()
		_, monitorErr := listener.AcceptUntil(time.Time{}, refuse)
		var reconnect *gateway.HarnessError
		if errors.As(monitorErr, &reconnect) {
			reconnectAfterPrompt = promptSent.Load()
			reconnectErr = errors.Join(monitorErr, c.Close())
			close(monitor)
		} else {
			close(monitor)
		}
	}()
	defer func() {
		stopErr := a.Stop()
		closeErr := steeringCloseErrors(listener.Close())
		<-accepted
		if connection != nil {
			closeErr = steeringCloseErrors(closeErr, connection.Close())
		}
		<-monitor
		serveErr := <-done
		if reconnectErr != nil {
			if reconnectAfterPrompt {
				err = errors.Join(err, reconnectErr)
			} else {
				reconnected := failure("launch_helper", 6, errors.Join(err, reconnectErr))
				reconnected.Cost = trial.Session.Cost
				var prior *agent.LaunchFailure
				if errors.As(err, &prior) && prior.Cost != nil {
					reconnected.Cost = prior.Cost
				}
				err = reconnected
			}
		}
		if errors.Is(serveErr, net.ErrClosed) || errors.Is(serveErr, io.EOF) {
			serveErr = nil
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
	trial.Session, err = a.Launch(launchContext, o.Launch)
	if err != nil {
		return trial, err
	}
	select {
	case <-monitor:
		if reconnectErr != nil {
			return trial, failure("launch_helper", 6, reconnectErr)
		}
	default:
	}
	if o.CredentialSeen != nil && steeringSessionCredential(trial.Session, o.CredentialSeen) {
		credentialBefore.Store(true)
	}
	if o.ReportBarrier != nil {
		if barrierErr := o.ReportBarrier(launchContext, server.lifetime.Segment); barrierErr != nil {
			return trial, failure("launch_isolation", 8, barrierErr)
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
		return trial, failure("launch_isolation", 8, errors.New("claude credential before prompt"))
	}
	if o.BeforeSend != nil {
		if err = o.BeforeSend(trial.Session); err != nil {
			return trial, err
		}
	}
	observeMu.Lock()
	if observeStopErr != nil {
		observeMu.Unlock()
		return trial, observeStopErr
	}
	if credentialBefore.Load() {
		observeMu.Unlock()
		return trial, failure("launch_isolation", 8, errors.New("claude credential before prompt"))
	}
	if o.StorePromptSent != nil {
		if markErr := o.StorePromptSent(); markErr != nil {
			observeMu.Unlock()
			return trial, &steeringEngineFault{markErr}
		}
	}
	promptSent.Store(true)
	observeMu.Unlock()
	trial.Observations, err = a.Send(ctx, steeringFraming+"\n\n"+liveString(o.Prompt["text"]))
	if credentialAfter.Load() {
		trial.Observations.Evidence = append(trial.Observations.Evidence, "claude_credential_seen")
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
