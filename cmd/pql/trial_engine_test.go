package main

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestTrialEngineFaultStopsAgent(t *testing.T) {
	for _, mode := range []string{"unknown_close", "credential_scan"} {
		t.Run(mode, func(t *testing.T) {
			o := loggedTrialOptions(t)
			cause := "unknown relay invocation"
			if mode == "unknown_close" {
				o.Gateway.Relay.CloseCall = func(_ context.Context, f relaywire.Close) error {
					return &relaywire.InvocationFault{Invocation: f.Invocation, Cause: cause}
				}
			}
			var reports func([]relaywire.Exchange, []relaywire.Refusal)
			if mode == "credential_scan" {
				cause = "cannot unmarshal bool"
				o.CredentialSeen = func(string) bool { return false }
				o.WatchReports = func(_ string, callback func([]relaywire.Exchange, []relaywire.Refusal)) func() {
					reports = callback
					return func() {}
				}
				o.Gateway.Relay.CloseCall = func(context.Context, relaywire.Close) error {
					reports([]relaywire.Exchange{{Request: json.RawMessage(`{"body":false}`)}}, nil)
					return nil
				}
			}
			a := &loggedTrialAgent{}
			stopped := make(chan struct{})
			var once sync.Once
			a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
			a.send = func() (agent.Observations, error) {
				if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
					return agent.Observations{}, err
				}
				select {
				case <-stopped:
				case <-time.After(2 * time.Second):
					t.Error("engine fault did not stop agent during Send")
				}
				return agent.Observations{}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if !isSteeringEngineFault(err) {
				t.Errorf("missing engine fault: %v", err)
			}
			if len(trial.Snapshot.Evidence) != 0 {
				t.Errorf("engine fault added rows: %+v", trial.Snapshot)
			}
			if err == nil || strings.Count(err.Error(), cause) != 1 {
				t.Errorf("cause must occur once: %v", err)
			}
		})
	}
}
