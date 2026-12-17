package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

func TestSteeringTrialAgentLimits(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, end := range []string{"turn_limit", "dollar_limit", "timeout"} {
		t.Run(end, func(t *testing.T) {
			cost := "0.125"
			a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: end, Cost: &cost}, nil }}
			trial, err := runSteeringTrial(context.Background(), a, base)
			if err != nil {
				t.Fatal(err)
			}
			if trial.Snapshot.End != end {
				t.Fatalf("snapshot=%+v", trial.Snapshot)
			}
			if end == "timeout" {
				if trial.Snapshot.Cost != nil {
					t.Fatalf("timeout kept cost %s", *trial.Snapshot.Cost)
				}
			} else if trial.Snapshot.Cost == nil || *trial.Snapshot.Cost != "0.125" {
				t.Fatalf("cost=%v", trial.Snapshot.Cost)
			}
		})
	}
}

// The subject records the call in its home, then hangs, so the call is at the
// subject when the interrupt arrives. Only the interrupt can end it early.
func TestSteeringTrialInterruptActiveCall(t *testing.T) {
	o := loggedTrialOptions(t)
	o.Gateway.Server.Forwarded = map[string]int{"hang": 1}
	o.Gateway.Server.CallBound = 30 * time.Second
	calls := filepath.Join(o.Gateway.Environment.Home, "steering-calls.jsonl")
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	a := &loggedTrialAgent{}
	stopped := make(chan struct{})
	var once sync.Once
	a.stop = func() error { once.Do(func() { close(stopped) }); return nil }
	var interrupted time.Time
	a.send = func() (agent.Observations, error) {
		if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"hang","arguments":{}}}`), a.options.FrameBytes); err != nil {
			return agent.Observations{}, err
		}
		tick := time.NewTicker(5 * time.Millisecond)
		defer tick.Stop()
		limit := time.After(10 * time.Second)
		for {
			if info, err := os.Stat(calls); err == nil && info.Size() > 0 {
				break
			}
			select {
			case <-tick.C:
			case <-limit:
				return agent.Observations{}, errors.New("the call never reached the subject")
			}
		}
		interrupted = time.Now()
		cancel()
		<-stopped
		return agent.Observations{End: "result"}, nil
	}
	trial, err := runSteeringTrial(ctx, a, o)
	if err != nil {
		t.Fatal(err)
	}
	if waited := time.Since(interrupted); waited > 15*time.Second {
		t.Fatalf("interrupt waited %s for the active call's bound", waited)
	}
	if len(trial.Journal) != 1 || trial.Journal[0].Tool != "hang" {
		t.Fatalf("journal=%+v", trial.Journal)
	}
	assertLoggedTrial(t, trial, "interrupt", "operator_interrupt", false, nil)
}

// delayedInterruptContext keeps AfterFunc callbacks pending so another report
// can observe cancellation before the interrupt callback acquires the log.
type delayedInterruptContext struct {
	context.Context
	mu        sync.Mutex
	done      chan struct{}
	cancelled bool
}

func (c *delayedInterruptContext) Done() <-chan struct{} { return c.done }
func (c *delayedInterruptContext) Err() error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.cancelled {
		return context.Canceled
	}
	return nil
}
func (c *delayedInterruptContext) AfterFunc(func()) func() bool { return func() bool { return true } }
func (c *delayedInterruptContext) cancel() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.cancelled = true
	close(c.done)
}

func TestSteeringTrialInterruptBeforeOtherReport(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		ctx.cancel()
		report("request_bound")
		return agent.Observations{End: "result"}, nil
	}}
	trial, err := runSteeringTrial(ctx, a, o)
	if err != nil {
		t.Fatal(err)
	}
	assertLoggedTrial(t, trial, "interrupt", "operator_interrupt", false, nil)
	if len(trial.Snapshot.Evidence) != 2 || trial.Snapshot.Evidence[0].Row != "operator_interrupt" || trial.Snapshot.Evidence[1].Row != "request_bound" || !trial.Snapshot.Evidence[1].AfterEnd {
		t.Fatalf("evidence=%+v", trial.Snapshot.Evidence)
	}
}
