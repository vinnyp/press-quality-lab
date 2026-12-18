package main

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func withheldTrialCall(a *loggedTrialAgent, arguments string) error {
	if err := a.connection.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	raw := []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":` + arguments + `}}`)
	if err := gatewaywire.WriteFrame(a.connection, raw, a.options.FrameBytes); err != nil {
		return err
	}
	_, err := gatewaywire.ReadFrame(a.connection, a.options.FrameBytes)
	return steeringServeError(err)
}

func withheldSubjectLog(t *testing.T, o *steeringTrialOptions) string {
	t.Helper()
	home, err := o.Gateway.Subject.Workspace.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	o.Gateway.Environment.Home = home
	return filepath.Join(home, "steering-calls.jsonl")
}

func assertWithheldSubjectCalls(t *testing.T, path string, want int) {
	t.Helper()
	raw, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	if got := strings.Count(string(raw), "\n"); got != want {
		t.Fatalf("subject received %d calls, want %d: %s", got, want, raw)
	}
	if want > 0 && !strings.Contains(string(raw), `"name":"echo_result"`) {
		t.Fatalf("wrong subject call: %s", raw)
	}
}

func TestSteeringLoggedArrivalCredential(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"running", "launching", "harmless"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			subjectLog := withheldSubjectLog(t, &o)
			var opens atomic.Int32
			o.Gateway.Relay.OpenReady = func(f relaywire.Open) error {
				if f.SteeringTool {
					opens.Add(1)
				}
				return nil
			}
			o.CredentialSeen = func(s string) bool { return strings.Contains(s, "synthetic-Claude-value") }
			a := &loggedTrialAgent{}
			args := `{"text":"synthetic-Claude-value"}`
			if phase == "harmless" {
				args = `{"text":"harmless"}`
			}
			sent := false
			a.send = func() (agent.Observations, error) {
				sent = true
				err := withheldTrialCall(a, args)
				return agent.Observations{End: "result"}, err
			}
			if phase == "launching" {
				o.BeforeSend = func(agent.SessionReport) error { return withheldTrialCall(a, args) }
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if phase == "harmless" {
				assertWithheldSubjectCalls(t, subjectLog, 1)
				if err != nil || !sent || opens.Load() != 1 || len(trial.Journal) != 1 || trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0 {
					t.Fatalf("control: err=%v sent=%v opens=%d journal=%+v", err, sent, opens.Load(), trial.Journal)
				}
				return
			}
			assertWithheldSubjectCalls(t, subjectLog, 0)
			if opens.Load() != 0 || len(trial.Journal) != 0 {
				t.Fatalf("credential forwarded: opens=%d journal=%+v", opens.Load(), trial.Journal)
			}
			if phase == "launching" {
				var failure *agent.LaunchFailure
				if !errors.As(err, &failure) || failure.Row != "launch_isolation" || sent || trial.Snapshot.End != "" || trial.Snapshot.Cost != nil || len(trial.Snapshot.Evidence) != 0 {
					t.Fatalf("launch: %v sent=%v snapshot=%+v", err, sent, trial.Snapshot)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: false}}, nil)
				if len(trial.Snapshot.Evidence) != 1 {
					t.Fatalf("extra evidence: %+v", trial.Snapshot)
				}
			}
		})
	}
}

func TestSteeringLoggedOpenRecheck(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"request_bound", "claude_credential_seen", "operator_interrupt", "relay_failure", "agent_end"} {
		t.Run(row, func(t *testing.T) {
			o := base
			subjectLog := withheldSubjectLog(t, &o)
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			var opens, closes atomic.Int32
			opened := make(chan struct{})
			release := make(chan struct{})
			o.Gateway.Relay.OpenReady = func(f relaywire.Open) error {
				if f.SteeringTool {
					opens.Add(1)
					if row == "agent_end" {
						close(opened)
						<-release
					} else {
						report(row)
					}
				}
				return nil
			}
			o.Gateway.Relay.Close = func(_ context.Context, f relaywire.Close) error {
				if strings.Contains(f.Invocation, ":call:") {
					closes.Add(1)
				}
				return nil
			}
			a := &loggedTrialAgent{}
			// Keep the transport alive until the window has decided; Stop's connection
			// closure must not prevent the subject from exposing a wrongly sent call.
			a.stop = func() error {
				if row == "agent_end" {
					select {
					case <-release:
					default:
						close(release)
					}
				}
				return nil
			}
			a.send = func() (agent.Observations, error) {
				if row == "agent_end" {
					if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
						return agent.Observations{}, err
					}
					<-opened
					return agent.Observations{End: "result"}, nil
				}
				return agent.Observations{End: "result"}, withheldTrialCall(a, `{}`)
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if row == "relay_failure" {
				want = 1
			}
			assertWithheldSubjectCalls(t, subjectLog, want)
			if opens.Load() != 1 || closes.Load() != 1 || len(trial.Journal) != want {
				t.Fatalf("open recheck: opens=%d closes=%d journal=%+v", opens.Load(), closes.Load(), trial.Journal)
			}
			if want == 1 && (trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0) {
				t.Fatalf("relay call not answered: %+v", trial.Journal)
			}
		})
	}
}

func TestSteeringLoggedStopError(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"evidence", "natural", "launch", "ordinary"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			fault := errors.New("synthetic stop could not confirm exit")
			a := &loggedTrialAgent{}
			stopped := make(chan struct{})
			var stops atomic.Int32
			a.stop = func() error {
				n := stops.Add(1)
				if phase == "evidence" && n == 1 {
					close(stopped)
					return &agent.StopError{Cause: fault}
				}
				if phase == "evidence" {
					return steeringCloseErrors(a.connection.Close())
				}
				closeErr := steeringCloseErrors(a.connection.Close())
				if phase == "ordinary" {
					return errors.Join(closeErr, fault)
				}
				return errors.Join(closeErr, &agent.StopError{Cause: fault})
			}
			cost := "0.125"
			a.send = func() (agent.Observations, error) {
				if phase == "evidence" {
					report("record_bound")
					<-stopped
				}
				return agent.Observations{End: "result", Cost: &cost}, nil
			}
			if phase == "launch" {
				o.BeforeSend = func(agent.SessionReport) error { return &agent.LaunchFailure{Row: "launch_isolation"} }
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if !errors.Is(err, fault) || isSteeringEngineFault(err) != (phase != "ordinary") {
				t.Fatalf("stop error classification: %v", err)
			}
			switch phase {
			case "evidence":
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "record_bound", AfterEnd: false}}, nil)
				if len(trial.Snapshot.Evidence) != 1 {
					t.Fatalf("extra evidence: %+v", trial.Snapshot)
				}
			case "launch":
				if trial.Snapshot.End != "" || trial.Snapshot.Cost != nil || len(trial.Snapshot.Evidence) != 0 {
					t.Fatalf("launch snapshot: %+v", trial.Snapshot)
				}
			case "natural":
				if trial.Snapshot.End != "result" || trial.Snapshot.Cost == nil || *trial.Snapshot.Cost != "0.125" || len(trial.Snapshot.Evidence) != 0 {
					t.Fatalf("natural snapshot: %+v", trial.Snapshot)
				}
			case "ordinary":
				assertEndedWithoutRows(t, trial, "result", &cost)
			}
		})
	}
}
