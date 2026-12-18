package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// steeringRelay opens only after acknowledgement and closes only after reports.
// The run supplies these operations without coupling the gateway to a store.
type steeringRelay struct {
	OpenReady func(relaywire.Open) error
	Close     func(context.Context, relaywire.Close) error
	CloseCall func(context.Context, relaywire.Close) error
	BaseURL   func(string) string
}

type steeringGatewayOptions struct {
	Subject          mcp.Options
	Environment      unconfined.Settings
	Server           gateway.ServerConfig
	Relay            steeringRelay
	CallsPerStart    int
	ToolCalls        map[string]int
	AcceptOpenedCall func() bool
}

type steeringGateway struct {
	*gateway.Server
	relay    steeringRelay
	lifetime relaywire.Close
}

type steeringWindow struct {
	relay            steeringRelay
	frame            relaywire.Open
	acceptOpenedCall func() bool
}

func (w *steeringWindow) Open() error {
	if err := w.relay.OpenReady(w.frame); err != nil {
		return err
	}
	if w.acceptOpenedCall != nil && !w.acceptOpenedCall() {
		return errors.Join(&gateway.WithheldError{}, w.Close())
	}
	return nil
}
func (w *steeringWindow) Close() error {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return w.relay.Close(ctx, relaywire.Close{Invocation: w.frame.Invocation, Segment: w.frame.Segment})
}

// CloseContext keeps the wait inside the forwarded call's deadline.
func (w *steeringWindow) CloseContext(ctx context.Context) error {
	closeCall := w.relay.CloseCall
	if closeCall == nil {
		closeCall = w.relay.Close
	}
	return closeCall(ctx, relaywire.Close{Invocation: w.frame.Invocation, Segment: w.frame.Segment})
}

// startSteeringGateway gives each trial its own segment, before starting the
// subject. StartServer completes initialize and listing before it returns.
func startSteeringGateway(o steeringGatewayOptions) (*steeringGateway, error) {
	token, err := liveToken()
	if err != nil {
		return nil, err
	}
	segment := token[:16]
	id := "trial:" + segment
	lifetime := relaywire.Close{Invocation: id, Segment: segment}
	closeLifetime := func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return o.Relay.Close(ctx, lifetime)
	}
	if err := o.Relay.OpenReady(relaywire.Open{Invocation: id, Segment: segment, Server: id, Lifetime: true, CallLimit: o.CallsPerStart, Given: o.Environment.NeedsCredential}); err != nil {
		var opened *steeringOpenedLifetimeError
		if errors.As(err, &opened) {
			if closeErr := closeLifetime(); closeErr != nil && !steeringRelayGone(closeErr) {
				return nil, &steeringEngineFault{errors.Join(opened.error, closeErr)}
			}
			// A relay that has ended has closed every window; the launch row, the
			// held fault or the run-level relay end reports it.
			return nil, opened.error
		}
		return nil, err
	}
	o.Environment.BaseURL = o.Relay.BaseURL(segment)
	env, err := unconfined.Environment(o.Environment)
	if err != nil {
		return nil, errors.Join(err, closeLifetime())
	}
	o.Subject.Environment = env
	o.Subject.Launcher = unconfined.Launcher{}
	var order uint64
	o.Server.Window = func(name string) mcp.Window {
		order++
		return &steeringWindow{relay: o.Relay, acceptOpenedCall: o.AcceptOpenedCall, frame: relaywire.Open{Invocation: fmt.Sprintf("%s:call:%d", id, order), Segment: segment, Server: id, SteeringTool: true, CallLimit: o.ToolCalls[name], Given: o.Environment.NeedsCredential}}
	}
	server, err := gateway.StartServer(o.Subject, o.Server)
	if err != nil {
		if closeErr := closeLifetime(); closeErr != nil && !steeringRelayGone(closeErr) {
			return nil, &steeringEngineFault{errors.Join(err, closeErr)}
		}
		// A relay that has ended has closed every window; the run-level relay
		// end reports it.
		return nil, err
	}
	return &steeringGateway{Server: server, relay: o.Relay, lifetime: lifetime}, nil
}

func (s *steeringGateway) Close() error {
	subjectErr := s.Server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	return errors.Join(subjectErr, s.relay.Close(ctx, s.lifetime))
}

// steeringRelayCallbacks binds trial windows to the run's acknowledged relay
// opens and report barriers. The caller supplies the trial's refusal context.
func (s *liveCommandSource) steeringRelayCallbacks(recording unconfined.RelayRefusalContext) steeringRelay {
	return steeringRelay{
		OpenReady: func(frame relaywire.Open) error {
			context := recording
			context.TargetPrefix = "/" + s.config.Prefix + "/" + frame.Segment
			if s.steeringStore != nil {
				if err := s.steeringStore.OpenInvocation(frame.Invocation, context); err != nil {
					return &steeringEngineFault{err}
				}
			}
			return s.openReady(frame, recording)
		},
		Close:     s.relay.Close,
		CloseCall: s.relay.CloseCall,
		BaseURL: func(segment string) string {
			return fmt.Sprintf("http://127.0.0.1:%d/%s/%s", s.relay.Port(), s.config.Prefix, segment)
		},
	}
}

// The stop seam acknowledges a steering call before ending the relay. That
// call still reaches the subject; its closing barrier reports the relay end.
func steeringOpenError(frame relaywire.Open, ready <-chan struct{}, err error) error {
	if frame.SteeringTool {
		select {
		case <-ready:
			return nil
		default:
		}
	}
	return err
}

// steeringEngineFault preserves an engine I/O failure through launch cleanup.
type steeringEngineFault struct{ error }

func (e *steeringEngineFault) Unwrap() error { return e.error }

func isSteeringEngineFault(err error) bool {
	var fault *steeringEngineFault
	return errors.As(err, &fault)
}

// steeringOpenedLifetimeError requests cleanup after an acknowledged open is rejected.
// The caller closes the window after the observation lock has been released.
type steeringOpenedLifetimeError struct{ error }

func (e *steeringOpenedLifetimeError) Unwrap() error { return e.error }

// steeringRelayGone reports a close that failed only because the relay had ended.
func steeringRelayGone(err error) bool {
	var fault *relaywire.ClientFault
	var end *relaywire.ClientEnd
	return errors.As(err, &fault) || errors.As(err, &end)
}
