package main

import (
	"context"
	"errors"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringInterruptAfterFixedEnd(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, delayed := range []bool{false, true} {
		name := "callback"
		if delayed {
			name = "cancelled_send"
		}
		t.Run(name, func(t *testing.T) {
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			var trialCtx context.Context = ctx
			var cancelTrial = cancel
			if delayed {
				c := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
				trialCtx, cancelTrial = c, c.cancel
			}
			cost := "0.125"
			a := &loggedTrialAgent{}
			a.send = func() (agent.Observations, error) {
				a.options.End("turn_limit", &cost)
				cancelTrial()
				return agent.Observations{}, context.Canceled
			}
			trial, err := runSteeringTrial(trialCtx, a, base)
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("Send error lost: %v", err)
			}
			assertEndedWithoutRows(t, trial, "turn_limit", &cost)
		})
	}
}

func TestSteeringHelperCloseBoundary(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"before_end", "after_end", "teardown", "interrupt_close"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			o.HelperCloseWait = func(time.Duration) (<-chan time.Time, func()) {
				timer := time.NewTimer(10 * time.Millisecond)
				return timer.C, func() { timer.Stop() }
			}
			ctx := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
			stopped := make(chan struct{})
			var once sync.Once
			a := &loggedTrialAgent{}
			a.stop = func() error {
				once.Do(func() { close(stopped) })
				return steeringCloseErrors(a.connection.Close())
			}
			a.send = func() (agent.Observations, error) {
				if phase == "after_end" {
					a.options.End("result", nil)
				}
				if phase == "interrupt_close" {
					ctx.cancel()
				}
				if phase != "teardown" {
					connection, ok := a.connection.(*net.UnixConn)
					if !ok {
						return agent.Observations{}, errors.New("helper is not a Unix connection")
					}
					if err := connection.CloseWrite(); err != nil {
						return agent.Observations{}, err
					}
				}
				if phase == "after_end" {
					var b [1]byte
					if err := a.connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
						return agent.Observations{}, err
					}
					if _, err := a.connection.Read(b[:]); !errors.Is(err, io.EOF) {
						t.Errorf("helper close returned %v, want EOF", err)
						return agent.Observations{}, err
					}
				}
				if phase == "before_end" || phase == "interrupt_close" {
					select {
					case <-stopped:
					case <-time.After(5 * time.Second):
						t.Error("clean helper close did not stop trial")
					}
				}
				return agent.Observations{End: "result"}, nil
			}
			trial, err := runSteeringTrial(ctx, a, o)
			if err != nil {
				t.Fatal(err)
			}
			if phase == "before_end" {
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "gateway_failure"}}, nil)
			} else if phase == "interrupt_close" {
				assertLoggedTrial(t, trial, "interrupt", []steering.RowEvidence{{Row: "operator_interrupt"}}, nil)
			} else {
				assertEndedWithoutRows(t, trial, "result", nil)
			}
		})
	}
}
