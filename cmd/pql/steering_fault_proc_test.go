package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestSteeringRelayProcess(t *testing.T) {
	binary := liveFaultFixture(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	t.Setenv("PQL_TRIAL_RELAY_FIXTURE", "1")
	command := exec.CommandContext(ctx, binary, "-test.run=^TestSteeringRelayProcessScenario$", "-test.v")
	command.Env = os.Environ()
	if out, err := command.CombinedOutput(); err != nil {
		t.Fatalf("relay scenarios: %v\n%s", err, out)
	}
}

func TestSteeringRelayProcessScenario(t *testing.T) {
	if os.Getenv("PQL_TRIAL_RELAY_FIXTURE") != "1" {
		t.Skip("subprocess fixture")
	}
	for _, mode := range []string{"failure", "bound", "close_only", "unknown"} {
		for _, window := range []string{"lifetime", "call"} {
			if mode == "close_only" && window == "call" {
				continue
			}
			t.Run(mode+"_"+window, func(t *testing.T) {
				ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				defer cancel()
				o := loggedTrialOptions(t)
				checked, err := unconfined.CheckRelay(o.Gateway.Subject.Workspace)
				if err != nil {
					t.Fatal(err)
				}
				cfg := relaywire.Config{Mode: "live", Origin: "http://127.0.0.1:1", BasePath: "/trial_" + mode, Prefix: strings.Repeat("a", 32), Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(time.Second), MaxHeaderBytes: 65536}}
				source := &liveCommandSource{config: cfg, conformanceClosed: true}
				source.relay, err = unconfined.StartSteeringRelay(ctx, checked, cfg, time.Now(), source, &livemask.Adapter{Masker: livemask.New(nil, nil)})
				if err != nil {
					t.Fatal(err)
				}
				defer func() {
					stopCtx, stopCancel := context.WithTimeout(context.Background(), 5*time.Second)
					defer stopCancel()
					if _, err := source.relay.Stop(stopCtx); err != nil {
						t.Error(err)
					}
				}()
				callbacks := source.steeringRelayCallbacks(unconfined.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`)})
				var lifetime relaywire.Open
				open := callbacks.OpenReady
				callbacks.OpenReady = func(f relaywire.Open) error {
					if err := open(f); err != nil {
						return err
					}
					if f.Lifetime {
						lifetime = f
					}
					if f.SteeringTool && mode != "unknown" && mode != "close_only" {
						return source.relay.EngineRequest(relaywire.EngineRequest{ID: f.Invocation, Request: json.RawMessage(`{}`)})
					}
					return nil
				}
				o.Gateway.Relay = callbacks
				o.WatchCauses = source.watchSteeringCauses
				a := &loggedTrialAgent{}
				stopped := make(chan struct{})
				var once sync.Once
				a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
				cost := "0.125"
				a.send = func() (agent.Observations, error) {
					if mode == "close_only" {
						a.options.End("turn_limit", &cost)
						return agent.Observations{End: "result", Cost: &cost}, nil
					}
					if mode == "unknown" && window == "lifetime" {
						return agent.Observations{End: "result", Cost: &cost}, nil
					}
					if window == "call" {
						if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
							return agent.Observations{}, err
						}
					} else if err := source.relay.EngineRequest(relaywire.EngineRequest{ID: lifetime.Invocation, Request: json.RawMessage(`{}`)}); err != nil {
						return agent.Observations{}, err
					}
					if mode == "unknown" {
						if err := a.connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
							return agent.Observations{}, err
						}
						var b [1]byte
						if _, err := a.connection.Read(b[:]); err == nil {
							t.Error("unknown close served a result")
						}
						return agent.Observations{End: "result"}, nil
					}
					select {
					case <-stopped:
					case <-time.After(2 * time.Second):
						t.Error("relay fault did not stop the agent before Send returned")
					}
					return agent.Observations{End: "result", Cost: &cost}, nil
				}
				trial, err := runSteeringTrial(ctx, a, o)
				if mode == "unknown" {
					if !isSteeringEngineFault(err) {
						t.Fatalf("unknown close not engine fault: %v", err)
					}
					if len(trial.Snapshot.Evidence) != 0 {
						t.Fatalf("unknown close added evidence: %+v", trial.Snapshot)
					}
					return
				}
				var fault *relaywire.InvocationFault
				if !errors.As(err, &fault) {
					t.Fatalf("close acknowledgement fault lost: %v", err)
				}
				if mode == "close_only" {
					assertLoggedTrial(t, trial, "turn_limit", []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: true}}, &cost)
					return
				}
				row := "gateway_failure"
				if mode == "bound" {
					row = "request_bound"
				}
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: row, AfterEnd: false}}, nil)
			})
		}
	}
}
