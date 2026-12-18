package main

import (
	"context"
	"encoding/json"
	"errors"
	"runtime"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringCredentialValues(t *testing.T) {
	for _, raw := range []string{`{"text":"synthetic\u002dvalue"}`, `{"text":"synthetic\/value"}`, `{"synthetic\u002dvalue":[]}`, `{"a":[123456789]}`, `{"a":"synthetic\u002dvalue","a":"x"}`} {
		hit, err := steeringJSONCredential(json.RawMessage(raw), func(s string) bool {
			return strings.Contains(s, "synthetic-value") || strings.Contains(s, "synthetic/value") || strings.Contains(s, "123456789")
		})
		if err != nil || !hit {
			t.Fatalf("scan %s: %v %v", raw, hit, err)
		}
	}
	if _, err := steeringJSONCredential(json.RawMessage(`{"broken":`), func(string) bool { return false }); err == nil {
		t.Fatal("invalid JSON accepted")
	}
}

func TestSteeringLoggedLaunchCall(t *testing.T) {
	o := loggedTrialOptions(t)
	path := withheldSubjectLog(t, &o)
	a := &loggedTrialAgent{}
	o.BeforeSend = func(agent.SessionReport) error { return withheldTrialCall(a, `{}`) }
	a.send = func() (agent.Observations, error) {
		t.Error("prompt sent after launch call")
		return agent.Observations{End: "result"}, nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_helper" || len(trial.Journal) != 0 {
		t.Fatalf("trial=%+v error=%v", trial, err)
	}
	assertWithheldSubjectCalls(t, path, 0)
}

func TestSteeringLoggedEscapedArrival(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"launching", "running", "harmless"} {
		for index, args := range []string{`{"text":"synthetic\u002dvalue"}`, `{"text":"synthetic\/value"}`, `{"synthetic\u002dvalue":[]}`, `{"a":[123456789]}`, `{"a":"synthetic\u002dvalue","a":"x"}`} {
			t.Run(phase+"_"+strconv.Itoa(index), func(t *testing.T) {
				o := base
				path := withheldSubjectLog(t, &o)
				o.CredentialSeen = func(s string) bool {
					return phase != "harmless" && (strings.Contains(s, "synthetic-value") || strings.Contains(s, "synthetic/value") || strings.Contains(s, "123456789"))
				}
				a := &loggedTrialAgent{}
				a.send = func() (agent.Observations, error) {
					return agent.Observations{End: "result"}, withheldTrialCall(a, args)
				}
				if phase == "launching" {
					o.BeforeSend = func(agent.SessionReport) error { return withheldTrialCall(a, args) }
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				if phase == "harmless" {
					if err != nil || len(trial.Journal) != 1 {
						t.Fatalf("control %v %+v", err, trial.Journal)
					}
					assertWithheldSubjectCalls(t, path, 1)
					return
				}
				assertWithheldSubjectCalls(t, path, 0)
				if len(trial.Journal) != 0 {
					t.Fatal("credential journaled")
				}
				if phase == "launching" {
					var f *agent.LaunchFailure
					if !errors.As(err, &f) || f.Row != "launch_isolation" {
						t.Fatalf("launch: %v", err)
					}
				} else {
					if err != nil {
						t.Fatal(err)
					}
					assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: false}}, nil)
				}
			})
		}
	}
}

func TestSteeringLoggedCredentialName(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, phase := range []string{"launching", "running"} {
		t.Run(phase, func(t *testing.T) {
			o := base
			o.CredentialSeen = func(s string) bool { return strings.Contains(s, "synthetic_credential") }
			a := &loggedTrialAgent{}
			call := func() error {
				if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"synthetic_credential","arguments":{}}}`), a.options.FrameBytes); err != nil {
					return err
				}
				_, err := gatewaywire.ReadFrame(a.connection, a.options.FrameBytes)
				return steeringServeError(err)
			}
			a.send = func() (agent.Observations, error) { return agent.Observations{End: "result"}, call() }
			if phase == "launching" {
				o.BeforeSend = func(agent.SessionReport) error { return call() }
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if len(trial.Journal) != 0 {
				t.Fatalf("journal=%+v", trial.Journal)
			}
			if phase == "launching" {
				var f *agent.LaunchFailure
				if !errors.As(err, &f) || f.Row != "launch_isolation" {
					t.Fatalf("launch %v", err)
				}
			} else {
				if err != nil {
					t.Fatal(err)
				}
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: false}}, nil)
			}
		})
	}
}

func TestSteeringLoggedStoreFaultWithInterrupt(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	fault := errors.New("synthetic store read failure")
	o.BeforeSend = func(agent.SessionReport) error { cancel(); return &steeringEngineFault{fault} }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		t.Error("sent after store failure")
		return agent.Observations{}, nil
	}}
	trial, err := runSteeringTrial(ctx, a, o)
	if !isSteeringEngineFault(err) || !errors.Is(err, fault) || trial.Snapshot.End != "" {
		t.Fatalf("fault lost: %+v %v", trial.Snapshot, err)
	}
}

func TestSteeringLoggedNoMarkAfterLaunchFailure(t *testing.T) {
	o := loggedTrialOptions(t)
	var marked bool
	o.StorePromptSent = func() error { marked = true; return nil }
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	o.BeforeSend = func(agent.SessionReport) error { report("gateway_failure"); return nil }
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { t.Error("sent after failure"); return agent.Observations{}, nil }}
	_, err := runSteeringTrial(context.Background(), a, o)
	var failure *agent.LaunchFailure
	if marked || !errors.As(err, &failure) || failure.Row != "launch_helper" {
		t.Fatalf("marked=%v error=%v", marked, err)
	}
}

func TestSteeringLoggedResultCredential(t *testing.T) {
	o := loggedTrialOptions(t)
	o.Gateway.Environment.Declared = map[string]string{"LIVE_SUBJECT_STEERING": "{}", "LIVE_SUBJECT_API_KEY": "synthetic<value"}
	o.CredentialSeen = func(s string) bool { return strings.Contains(s, "synthetic<value") }
	a := &loggedTrialAgent{}
	a.send = func() (agent.Observations, error) {
		return agent.Observations{End: "result"}, withheldTrialCall(a, `{}`)
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(trial.Journal) != 1 || trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0 {
		t.Fatalf("journal=%+v", trial.Journal)
	}
	assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: false}}, nil)
}

func TestSteeringCloseAfterInterruptRecordsBeforeClose(t *testing.T) {
	for range 100 {
		interrupted := make(chan struct{})
		done := make(chan error, 1)
		var recorded atomic.Bool
		go func() {
			done <- steeringCloseAfterInterrupt(interrupted, func() error {
				if !recorded.Load() {
					return errors.New("subject closed before interrupt recorded")
				}
				return nil
			})
		}()
		for range 100 {
			runtime.Gosched()
		}
		recorded.Store(true)
		close(interrupted)
		if err := <-done; err != nil {
			t.Fatal(err)
		}
	}
}

func TestSteeringCompletedCredentialValues(t *testing.T) {
	for _, field := range []string{"result", "error"} {
		t.Run(field, func(t *testing.T) {
			for _, raw := range []string{`{"text":"synthetic\u002dvalue"}`, `{"text":"synthetic\/value"}`, `{"synthetic\u002dvalue":[]}`, `{"a":[123456789]}`} {
				call := gateway.CallRecord{}
				if field == "result" {
					call.Result = json.RawMessage(raw)
				} else {
					call.RPCError = json.RawMessage(raw)
				}
				for _, credential := range []bool{false, true} {
					found, err := steeringCallCredential(call, func(s string) bool {
						return credential && (strings.Contains(s, "synthetic-value") || strings.Contains(s, "synthetic/value") || strings.Contains(s, "123456789"))
					})
					if err != nil || found != credential {
						t.Fatalf("%s found=%v error=%v", field, found, err)
					}
				}
			}
			call := gateway.CallRecord{}
			if field == "result" {
				call.Result = json.RawMessage(`{`)
			} else {
				call.RPCError = json.RawMessage(`{`)
			}
			if _, err := steeringCallCredential(call, nil); err == nil {
				t.Fatal("malformed answer scanned clean")
			}
		})
	}
}
