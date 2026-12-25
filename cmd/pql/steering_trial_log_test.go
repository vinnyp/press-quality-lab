package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type loggedTrialAgent struct {
	options       agent.LaunchOptions
	connection    net.Conn
	send          func() (agent.Observations, error)
	stop          func() error
	launch        func() error
	evidenceStops atomic.Int32
	totalStops    atomic.Int32
	sending       atomic.Bool
}

func (a *loggedTrialAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	a.options = o
	if a.launch != nil {
		if err := a.launch(); err != nil {
			return agent.SessionReport{}, err
		}
	}
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", o.Socket)
	if err != nil {
		return agent.SessionReport{}, err
	}
	a.connection = c
	if err := gatewaywire.WriteHello(c, gatewaywire.Hello{Token: o.Token, BuildID: o.BuildID, Version: 1}, o.FrameBytes); err != nil {
		return agent.SessionReport{}, err
	}
	return agent.SessionReport{Models: []string{"synthetic-model"}}, nil
}

func (a *loggedTrialAgent) Send(context.Context, string) (agent.Observations, error) {
	a.sending.Store(true)
	defer a.sending.Store(false)
	return a.send()
}

func (a *loggedTrialAgent) Stop() error {
	a.totalStops.Add(1)
	if a.sending.Load() {
		a.evidenceStops.Add(1)
	}
	if a.stop != nil {
		return a.stop()
	}
	if a.connection != nil {
		return steeringCloseErrors(a.connection.Close())
	}
	return nil
}

func loggedTrialOptions(t *testing.T) steeringTrialOptions {
	t.Helper()
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	return steeringTrialOptions{
		Gateway: steeringGatewayOptions{
			Subject: mcp.Options{Workspace: w, Copy: copy, Args: []string{"mcp"}, Revision: "2025-11-25", Budget: func(d time.Duration) (mcp.Timing, error) {
				return mcp.Timing{Elapsed: d, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: d >= 10*time.Second}, nil
			}},
			Environment: unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", Declared: map[string]string{"LIVE_SUBJECT_STEERING": "{}"}},
			Relay:       steeringRelay{OpenReady: func(relaywire.Open) error { return nil }, Close: func(context.Context, relaywire.Close) error { return nil }, BaseURL: func(string) string { return "http://127.0.0.1:1" }},
			Server:      gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 4096, CallBound: time.Second, Forwarded: map[string]int{"echo_result": 1}, RefusalText: "unavailable", SubjectGoneText: "gone", SubjectFaultedText: "faulted", PastBoundText: "past bound", ResultTooLargeText: "too large", MethodNotFoundText: "unknown", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: livemask.New(nil, nil)},
		},
		Launch: agent.LaunchOptions{Prompt: "synthetic-prompt", BuildID: "synthetic-build"},
		Prompt: strictjson.Object{"text": "synthetic request"},
	}
}

func assertLoggedTrial(t *testing.T, trial steeringTrial, end string, evidence []steering.RowEvidence, cost *string) {
	t.Helper()
	if trial.Snapshot.End != end || (trial.Snapshot.Cost == nil) != (cost == nil) || cost != nil && *trial.Snapshot.Cost != *cost {
		t.Fatalf("end and cost: %+v; want %s cost %v", trial.Snapshot, end, cost)
	}
	if !slices.Equal(trial.Snapshot.Evidence, evidence) {
		t.Fatalf("evidence=%+v want=%+v", trial.Snapshot.Evidence, evidence)
	}
}

func TestSteeringLoggedTrialEnd(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"gateway_failure", "relay_failure", "operator_interrupt", "request_bound", "claude_credential_seen"} {
		for _, late := range []bool{false, true} {
			name := row + "_before"
			if late {
				name = row + "_after"
			}
			t.Run(name, func(t *testing.T) {
				o := base
				var report func(string)
				o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
				cost := "0.125"
				stopped := make(chan struct{})
				var once sync.Once
				a := &loggedTrialAgent{}
				a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
				a.send = func() (agent.Observations, error) {
					if !late {
						report(row)
						<-stopped
					}
					return agent.Observations{End: "result", Cost: &cost}, nil
				}
				if late {
					o.Reports = func(string) ([]relaywire.Exchange, []relaywire.Refusal, []bool) { report(row); return nil, nil, nil }
				}
				trial, err := runSteeringTrial(context.Background(), a, o)
				if err != nil {
					t.Fatal(err)
				}
				end := "harness_stop"
				var wantCost *string
				if row == "operator_interrupt" {
					end = "interrupt"
				}
				if late {
					end = "result"
					wantCost = &cost
				}
				if late && row == "operator_interrupt" {
					assertEndedWithoutRows(t, trial, end, wantCost)
				} else {
					assertLoggedTrial(t, trial, end, []steering.RowEvidence{{Row: row, AfterEnd: late}}, wantCost)
				}
				facts, factErr := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
				if factErr != nil || facts.End != end {
					t.Fatalf("snapshot end changed after trial: %+v %v", facts, factErr)
				}
				wantStops := int32(1)
				if late {
					wantStops = 0
				}
				if got := a.evidenceStops.Load(); got != wantStops {
					t.Fatalf("evidence Stop calls=%d want %d", got, wantStops)
				}
			})
		}
	}
}

func TestSteeringLoggedAgentEndEvidence(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"gateway_failure", "usage_limit", "model_service", "transcript_truncated", "transcript_unclassified", "permission_mode"} {
		t.Run(row, func(t *testing.T) {
			o := base
			cost := "0.125"
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				return agent.Observations{End: "result", Cost: &cost, Evidence: []string{row}}, nil
			}}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil {
				t.Fatal(err)
			}
			end := "result"
			if row == "transcript_unclassified" {
				end = "harness_stop"
			}
			assertLoggedTrial(t, trial, end, []steering.RowEvidence{{Row: row, AfterEnd: true}}, &cost)
			facts, err := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
			if err != nil {
				t.Fatal(err)
			}
			if facts.End != end || len(facts.Evidence) != 1 || !facts.Evidence[0].AfterEnd {
				t.Fatalf("facts rebuilt the end: %+v", facts)
			}
		})
	}
}

func TestSteeringLoggedSyntheticBeforeEnd(t *testing.T) {
	o := loggedTrialOptions(t)
	cost := "0.125"
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		return agent.Observations{End: "result", Cost: &cost, Models: []string{"<synthetic>"}}, nil
	}}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "model_service", AfterEnd: false}}, nil)
}

func TestSteeringLoggedPromptWrite(t *testing.T) {
	o := loggedTrialOptions(t)
	cost := "0.125"
	fault := errors.New("synthetic prompt write failed")
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		return agent.Observations{End: "result", Cost: &cost}, &agent.PromptWriteError{Cause: fault}
	}}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) {
		t.Fatalf("write error=%v", err)
	}
	assertLoggedTrial(t, trial, "no_result", []steering.RowEvidence{{Row: "transcript_truncated", AfterEnd: true}}, nil)
	facts, factErr := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if factErr != nil {
		t.Fatal(factErr)
	}
	decision, decideErr := steering.DecideTrial(facts)
	if decideErr != nil {
		t.Fatal(decideErr)
	}
	reported, charged := steeringTrialCost(trial.Snapshot, decision, "5.78")
	if decision.ErroredRow == nil || *decision.ErroredRow != "transcript_truncated" || reported != nil || charged != "5.78" {
		t.Fatalf("failed prompt write charged %s, reported %v, decision %+v", charged, reported, decision)
	}
}

func TestSteeringLoggedConcurrentCauses(t *testing.T) {
	o := loggedTrialOptions(t)
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	stopped := make(chan struct{})
	var once sync.Once
	a := &loggedTrialAgent{}
	a.stop = func() error { once.Do(func() { close(stopped) }); return steeringCloseErrors(a.connection.Close()) }
	a.send = func() (agent.Observations, error) {
		start := make(chan struct{})
		var wg sync.WaitGroup
		for _, row := range []string{"request_bound", "gateway_failure"} {
			wg.Add(1)
			go func() { defer wg.Done(); <-start; report(row) }()
		}
		close(start)
		wg.Wait()
		<-stopped
		return agent.Observations{End: "result"}, nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	if trial.Snapshot.End != "harness_stop" || trial.Snapshot.Cost != nil || len(trial.Snapshot.Evidence) != 2 || a.evidenceStops.Load() != 1 || a.totalStops.Load() != 2 {
		t.Fatalf("concurrent causes: %+v stops=%d", trial.Snapshot, a.evidenceStops.Load())
	}
}

func TestSteeringLoggedCallbackStop(t *testing.T) {
	o := loggedTrialOptions(t)
	o.CredentialSeen = func(s string) bool { return strings.Contains(s, "synthetic-Claude-value") }
	callbackDone := make(chan struct{})
	stopped := make(chan struct{})
	var once sync.Once
	a := &loggedTrialAgent{}
	a.stop = func() error {
		timer := time.NewTimer(5 * time.Second)
		defer timer.Stop()
		select {
		case <-callbackDone:
		case <-timer.C:
			return errors.New("Stop waited for its own output callback")
		}
		once.Do(func() { close(stopped) })
		return steeringCloseErrors(a.connection.Close())
	}
	a.send = func() (agent.Observations, error) {
		a.options.Observe([]byte("synthetic-Claude-value"))
		close(callbackDone)
		<-stopped
		return agent.Observations{End: "result"}, nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: false}}, nil)
}

func TestSteeringLoggedLateReports(t *testing.T) {
	o := loggedTrialOptions(t)
	var observer func([]relaywire.Exchange, []relaywire.Refusal)
	o.WatchReports = func(_ string, f func([]relaywire.Exchange, []relaywire.Refusal)) func() {
		observer = f
		return func() {}
	}
	x := relaywire.Exchange{Class: "remote-failed", Attribution: json.RawMessage(`{"closed":"completed"}`)}
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		observer([]relaywire.Exchange{x}, nil)
		return agent.Observations{End: "result"}, nil
	}}
	o.Reports = func(string) ([]relaywire.Exchange, []relaywire.Refusal, []bool) {
		observer(nil, []relaywire.Refusal{{Record: json.RawMessage(`{"rule":"QL32"}`)}})
		return []relaywire.Exchange{x}, []relaywire.Refusal{{Record: json.RawMessage(`{"rule":"QL32"}`)}}, []bool{false, true}
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	facts, err := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Traffic) != 2 || facts.Traffic[0].AfterEnd || !facts.Traffic[1].AfterEnd {
		t.Fatalf("relay timing: %+v", facts.Traffic)
	}
}

func TestSteeringLoggedLaunchInterrupt(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	cost := "0.125"
	a := &loggedTrialAgent{launch: func() error { cancel(); return &agent.LaunchFailure{Row: "launch_agent", Cost: &cost} }}
	trial, err := runSteeringTrial(ctx, a, o)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != "launch_interrupted" || failure.Cost != nil || trial.Snapshot.End != "" {
		t.Fatalf("interrupt and launch failure: %v %+v", err, trial.Snapshot)
	}
}

func TestSteeringLoggedStoredOutput(t *testing.T) {
	o := loggedTrialOptions(t)
	o.CredentialSeen = func(s string) bool { return strings.Contains(s, "live-subject") }
	cost := "0.125"
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: "result", Cost: &cost}, nil }}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	assertLoggedTrial(t, trial, "result", []steering.RowEvidence{{Row: "claude_credential_seen", AfterEnd: true}}, &cost)
}

func TestSteeringLoggedHelperWriteAfterEnd(t *testing.T) {
	o := loggedTrialOptions(t)
	cost := "0.125"
	fault := errors.New("synthetic helper write failed")
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { return agent.Observations{End: "result", Cost: &cost}, nil }}
	a.stop = func() error { return errors.Join(steeringCloseErrors(a.connection.Close()), fault) }
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) {
		t.Fatalf("helper write error=%v", err)
	}
	assertEndedWithoutRows(t, trial, "result", &cost)
}

func TestSteeringLoggedSecondHelper(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, late := range []bool{false, true} {
		name := "before"
		if late {
			name = "after"
		}
		t.Run(name, func(t *testing.T) {
			o := base
			cost := "0.125"
			a := &loggedTrialAgent{}
			second := func() error {
				c, err := net.Dial("unix", a.options.Socket)
				if err != nil {
					return err
				}
				defer func() {
					if err := c.Close(); err != nil {
						t.Error(err)
					}
				}()
				if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
					return err
				}
				if err := gatewaywire.WriteHello(c, gatewaywire.Hello{Token: a.options.Token, BuildID: a.options.BuildID, Version: 1}, a.options.FrameBytes); err != nil {
					return err
				}
				var b [1]byte
				_, err = c.Read(b[:])
				if errors.Is(err, io.EOF) {
					return nil
				}
				return err
			}
			stopped := make(chan struct{})
			var once sync.Once
			a.stop = func() error {
				var err error
				once.Do(func() {
					if late {
						err = second()
					}
					close(stopped)
				})
				return errors.Join(err, steeringCloseErrors(a.connection.Close()))
			}
			a.send = func() (agent.Observations, error) {
				if !late {
					if err := second(); err != nil {
						return agent.Observations{}, err
					}
					<-stopped
				}
				return agent.Observations{End: "result", Cost: &cost}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			var reconnect *gateway.HarnessError
			if !errors.As(err, &reconnect) {
				t.Fatalf("second helper error lost: %v", err)
			}
			end := "harness_stop"
			var reported *string
			if late {
				end = "result"
				reported = &cost
			}
			assertLoggedTrial(t, trial, end, []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: late}}, reported)
		})
	}
}

func TestSteeringLoggedBoundCost(t *testing.T) {
	cost := "0.125"
	snapshot := steering.TrialSnapshot{End: "result", Cost: &cost}
	facts := steering.TrialFacts{End: "result", Models: make([]string, 4097)}
	decision, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	reported, charged := steeringTrialCost(snapshot, decision, "5.78")
	if decision.End != "harness_stop" || reported != nil || charged != "5.78" {
		t.Fatalf("bound end=%s cost=%v charged=%s", decision.End, reported, charged)
	}
	snapshot = steering.TrialSnapshot{End: "no_result"}
	decision = steering.TrialDecision{End: "no_result"}
	reported, charged = steeringTrialCost(snapshot, decision, "5.78")
	if reported != nil || charged != "5.78" {
		t.Fatalf("no_result cost=%v charged=%s", reported, charged)
	}
}

func TestSteeringLoggedSendError(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, result := range []bool{false, true} {
		name := "without_result"
		if result {
			name = "after_result"
		}
		t.Run(name, func(t *testing.T) {
			cost := "0.125"
			fault := errors.New("synthetic gateway write failed")
			a := &loggedTrialAgent{send: func() (agent.Observations, error) {
				if result {
					return agent.Observations{End: "result", Cost: &cost}, fault
				}
				return agent.Observations{}, fault
			}}
			trial, err := runSteeringTrial(context.Background(), a, base)
			if !errors.Is(err, fault) {
				t.Fatalf("send error=%v", err)
			}
			end := "harness_stop"
			var reported *string
			if result {
				end = "result"
				reported = &cost
			}
			if result {
				assertEndedWithoutRows(t, trial, end, reported)
			} else {
				assertLoggedTrial(t, trial, end, []steering.RowEvidence{{Row: "gateway_failure", AfterEnd: false}}, reported)
			}
		})
	}
}

func TestSteeringLoggedPromptMarkFailure(t *testing.T) {
	o := loggedTrialOptions(t)
	fault := errors.New("synthetic prompt mark write failed")
	o.StorePromptSent = func() error { return fault }
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	sent := false
	a := &loggedTrialAgent{send: func() (agent.Observations, error) { sent = true; return agent.Observations{End: "result"}, nil }}
	a.stop = func() error { report("operator_interrupt"); return steeringCloseErrors(a.connection.Close()) }
	trial, err := runSteeringTrial(context.Background(), a, o)
	var engine *steeringEngineFault
	if !errors.Is(err, fault) || !errors.As(err, &engine) || sent || trial.Snapshot.End != "" || trial.Snapshot.Cost != nil || len(trial.Snapshot.Evidence) != 0 {
		t.Fatalf("mark failure began trial: err=%v sent=%v snapshot=%+v", err, sent, trial.Snapshot)
	}
}

func TestSteeringLoggedInterruptWinsCancelledSend(t *testing.T) {
	o := loggedTrialOptions(t)
	ctx := &delayedInterruptContext{Context: context.Background(), done: make(chan struct{})}
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		ctx.cancel()
		return agent.Observations{}, ctx.Err()
	}}
	trial, err := runSteeringTrial(ctx, a, o)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("send error=%v", err)
	}
	assertLoggedTrial(t, trial, "interrupt", []steering.RowEvidence{{Row: "operator_interrupt"}}, nil)
}

func TestSteeringLoggedUnknownEvidenceEngineFault(t *testing.T) {
	o := loggedTrialOptions(t)
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		return agent.Observations{End: "result", Evidence: []string{"unknown"}}, nil
	}}
	_, err := runSteeringTrial(context.Background(), a, o)
	var engine *steeringEngineFault
	if !errors.As(err, &engine) {
		t.Fatalf("unknown evidence lost: %v", err)
	}
}

func TestSteeringLoggedLaunchTeardownDoesNotChooseRow(t *testing.T) {
	o := loggedTrialOptions(t)
	o.BeforeSend = func(agent.SessionReport) error { return &steeringStopped{"model_changed"} }
	a := &loggedTrialAgent{}
	a.stop = func() error {
		// A malformed frame during teardown is an effect of the failed launch.
		writeErr := gatewaywire.WriteFrame(a.connection, []byte(`bad`), a.options.FrameBytes)
		return errors.Join(writeErr, steeringCloseErrors(a.connection.Close()))
	}
	_, err := runSteeringTrial(context.Background(), a, o)
	var failed *agent.LaunchFailure
	var stopped *steeringStopped
	if errors.As(err, &failed) || !errors.As(err, &stopped) {
		t.Fatalf("teardown chose launch row: %v", err)
	}
}

func TestSteeringLoggedBeforePromptCauses(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"request_bound", "gateway_failure", "relay_failure"} {
		t.Run(row, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			o.BeforeSend = func(agent.SessionReport) error { report(row); return nil }
			sent := false
			a := &loggedTrialAgent{send: func() (agent.Observations, error) { sent = true; return agent.Observations{End: "result"}, nil }}
			_, err := runSteeringTrial(context.Background(), a, o)
			var failed *agent.LaunchFailure
			want := "launch_helper"
			if row == "relay_failure" {
				want = "launch_relay"
			}
			if sent || !errors.As(err, &failed) || failed.Row != want || failed.Cause == nil {
				t.Fatalf("before prompt %s: sent=%v err=%v", row, sent, err)
			}
			var checkCause func(error)
			checkCause = func(e error) {
				if f, ok := e.(*agent.LaunchFailure); ok && f.Cause == nil {
					t.Fatal("launch failure has nil cause")
				}
				if joined, ok := e.(interface{ Unwrap() []error }); ok {
					for _, child := range joined.Unwrap() {
						checkCause(child)
					}
				}
				if wrapped, ok := e.(interface{ Unwrap() error }); ok {
					checkCause(wrapped.Unwrap())
				}
			}
			checkCause(err)
			if row == "request_bound" && !strings.Contains(failed.Cause.Error(), "request bound was reached before the prompt") {
				t.Fatalf("missing bound cause: %v", failed.Cause)
			}
		})
	}
}

func TestSteeringLoggedUnexpectedErrorDiagnostic(t *testing.T) {
	o := loggedTrialOptions(t)
	fault := errors.New("synthetic post prompt fault")
	a := &loggedTrialAgent{send: func() (agent.Observations, error) {
		return agent.Observations{End: "result"}, fault
	}}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) {
		t.Fatalf("post prompt error lost: %v", err)
	}
	assertEndedWithoutRows(t, trial, "result", nil)
}

func loggedCall(t *testing.T, a *loggedTrialAgent) {
	t.Helper()
	if err := gatewaywire.WriteFrame(a.connection, []byte(`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"echo_result","arguments":{}}}`), a.options.FrameBytes); err != nil {
		t.Fatal(err)
	}
}

func TestSteeringLoggedWithheldAfterStop(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, ownEnd := range []bool{false, true} {
		name := "evidence"
		if ownEnd {
			name = "agent_end"
		}
		t.Run(name, func(t *testing.T) {
			o := base
			o.Gateway.Server.Forwarded = map[string]int{"echo_result": 8}
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			var requests atomic.Int32
			o.Gateway.Relay.OpenReady = func(f relaywire.Open) error {
				if f.SteeringTool {
					requests.Add(1)
				}
				return nil
			}
			a := &loggedTrialAgent{}
			var once sync.Once
			withheld := func() {
				loggedCall(t, a)
				if err := a.connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
					t.Error(err)
				}
				response, err := gatewaywire.ReadFrame(a.connection, a.options.FrameBytes)
				if len(response) != 0 || err == nil {
					t.Errorf("withheld call returned %s error=%v", response, err)
				}
			}
			a.stop = func() error {
				if ownEnd {
					once.Do(withheld)
				}
				return nil
			}
			a.send = func() (agent.Observations, error) {
				loggedCall(t, a)
				if _, err := gatewaywire.ReadFrame(a.connection, a.options.FrameBytes); err != nil {
					return agent.Observations{}, err
				}
				if !ownEnd {
					report("request_bound")
					withheld()
				}
				return agent.Observations{End: "result"}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil || len(trial.Journal) != 1 || requests.Load() != 1 {
				t.Fatalf("withheld call journal=%+v requests=%d err=%v", trial.Journal, requests.Load(), err)
			}
			if ownEnd && len(trial.Snapshot.Evidence) != 0 {
				t.Fatalf("withheld alone added evidence: %+v", trial.Snapshot)
			}
		})
	}
}

func TestSteeringLoggedCompletion(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, credential := range []bool{false, true} {
		name := "evidence_during_call"
		if credential {
			name = "credential_result"
		}
		t.Run(name, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			if credential {
				o.Gateway.Environment.Declared = map[string]string{"LIVE_SUBJECT_STEERING": "{}", "LIVE_SUBJECT_API_KEY": "synthetic-Claude-value"}
				o.CredentialSeen = func(s string) bool { return strings.Contains(s, "synthetic-Claude-value") }
			}
			closed := make(chan struct{})
			o.Gateway.Relay.CloseCall = func(context.Context, relaywire.Close) error {
				if !credential {
					report("request_bound")
				}
				close(closed)
				return nil
			}
			a := &loggedTrialAgent{stop: func() error { return nil }}
			a.send = func() (agent.Observations, error) {
				loggedCall(t, a)
				if err := a.connection.SetReadDeadline(time.Now().Add(5 * time.Second)); err != nil {
					return agent.Observations{}, err
				}
				response, err := gatewaywire.ReadFrame(a.connection, a.options.FrameBytes)
				if len(response) != 0 || err == nil {
					t.Errorf("stopped call returned %s err=%v", response, err)
				}
				return agent.Observations{End: "result"}, nil
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil {
				t.Fatal(err)
			}
			select {
			case <-closed:
			default:
				t.Fatal("call never completed its window")
			}
			if len(trial.Journal) != 1 || trial.Journal[0].Outcome != "forwarded" {
				t.Fatalf("in flight entry lost: %+v", trial.Journal)
			}
			row := "request_bound"
			if credential {
				row = "claude_credential_seen"
			}
			assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: row, AfterEnd: false}}, nil)
		})
	}
}

func TestSteeringLoggedReconnectBeforeSocketClose(t *testing.T) {
	log := steering.NewTrialLog()
	if err := log.PromptSent(); err != nil {
		t.Fatal(err)
	}
	reported, release := make(chan struct{}), make(chan struct{})
	listener, err := gateway.Listen("", gateway.Config{Token: "synthetic_token", BuildID: "synthetic_build", Version: 1, FrameBytes: 4096, AcceptTimeout: time.Second, HelloTimeout: time.Second, OnReconnect: steeringReconnect(func(row string) {
		if err := log.ReportEvidence(row); err != nil {
			t.Error(err)
		}
		close(reported)
		<-release
	})})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := steeringCloseErrors(listener.Close()); err != nil {
			t.Error(err)
		}
	}()
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	accept := make(chan error, 1)
	go func() {
		c, err := listener.Accept()
		if err != nil {
			accept <- err
			return
		}
		closeErr := c.Close()
		_, err = listener.Accept()
		accept <- errors.Join(closeErr, err)
	}()
	hello := func() net.Conn {
		t.Helper()
		c, err := net.DialTimeout("unix", listener.Path(), time.Second)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if err := c.Close(); err != nil {
				t.Error(err)
			}
		})
		if err := gatewaywire.WriteHello(c, gatewaywire.Hello{Token: "synthetic_token", BuildID: "synthetic_build", Version: 1}, 4096); err != nil {
			t.Fatal(err)
		}
		return c
	}
	first := hello()
	if err := first.SetReadDeadline(time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	var b [1]byte
	if _, err := first.Read(b[:]); !errors.Is(err, io.EOF) {
		t.Fatalf("first accept: %v", err)
	}
	second := hello()
	select {
	case <-reported:
	case <-time.After(5 * time.Second):
		t.Fatal("second helper was not reported")
	}
	if s := log.Snapshot(); s.End != "harness_stop" || len(s.Evidence) != 1 || s.Evidence[0].Row != "gateway_failure" || s.Evidence[0].AfterEnd {
		t.Fatalf("second helper not logged: %+v", s)
	}
	if err := second.SetReadDeadline(time.Now()); err != nil {
		t.Fatal(err)
	}
	_, err = second.Read(b[:])
	var timeout net.Error
	if !errors.As(err, &timeout) || !timeout.Timeout() {
		t.Fatalf("socket closed before row: %v", err)
	}
	releaseOnce.Do(func() { close(release) })
	var reconnect *gateway.HarnessError
	if err := <-accept; !errors.As(err, &reconnect) {
		t.Fatalf("second helper accept: %v", err)
	}
}

func TestSteeringLoggedWithheldJoinedFailure(t *testing.T) {
	fault := errors.New("synthetic independent serving failure")
	for _, e := range []error{&gateway.WithheldError{}, errors.Join(&gateway.WithheldError{}, fault), fmt.Errorf("wrapped: %w", errors.Join(&gateway.WithheldError{}, fault))} {
		got := steeringServeError(e)
		if errors.Is(e, fault) != errors.Is(got, fault) {
			t.Fatalf("independent failure lost: %v", got)
		}
		var withheld *gateway.WithheldError
		if errors.As(got, &withheld) {
			t.Fatalf("withheld escaped filtering: %v", got)
		}
	}
}

func TestSteeringLoggedDrainActiveCall(t *testing.T) {
	o := loggedTrialOptions(t)
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	stopped, finish := make(chan struct{}), make(chan struct{})
	var stops atomic.Int32
	a := &loggedTrialAgent{stop: func() error {
		switch stops.Add(1) {
		case 1:
			close(stopped)
		case 2:
			close(finish)
		}
		return nil
	}}
	o.Gateway.Relay.CloseCall = func(context.Context, relaywire.Close) error {
		report("request_bound")
		<-finish // Teardown has begun; the active call still owns its bound.
		return nil
	}
	a.send = func() (agent.Observations, error) {
		loggedCall(t, a)
		<-stopped
		return agent.Observations{End: "result"}, nil
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if err != nil {
		t.Fatal(err)
	}
	if len(trial.Journal) != 1 || trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0 {
		t.Fatalf("active call did not finish: %+v", trial.Journal)
	}
	assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "request_bound", AfterEnd: false}}, nil)
}

func TestSteeringLoggedLaunchTeardownKeepsEvidence(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"operator_interrupt", "relay_failure", "claude_credential_seen"} {
		t.Run(row, func(t *testing.T) {
			o := base
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			o.BeforeSend = func(agent.SessionReport) error { return &steeringStopped{"model_changed"} }
			a := &loggedTrialAgent{}
			a.stop = func() error { report(row); return steeringCloseErrors(a.connection.Close()) }
			_, err := runSteeringTrial(context.Background(), a, o)
			var failed *agent.LaunchFailure
			want := map[string]string{"operator_interrupt": "launch_interrupted", "relay_failure": "launch_relay", "claude_credential_seen": "launch_isolation"}[row]
			if !errors.As(err, &failed) || failed.Row != want || failed.Cause == nil {
				t.Fatalf("late launch evidence lost: %v", err)
			}
		})
	}
}

// A stop closes the agent's connection, so errors that follow it are its effect.
// record_bound is the last row of LS30's table: any added row would outrank it.
func TestSteeringLoggedStopKeepsItsCause(t *testing.T) {
	o := loggedTrialOptions(t)
	var report func(string)
	o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
	fault := errors.New("synthetic connection broken by the stop")
	stopped := make(chan struct{})
	var once sync.Once
	a := &loggedTrialAgent{}
	a.stop = func() error {
		writeErr := gatewaywire.WriteFrame(a.connection, []byte(`bad`), a.options.FrameBytes)
		once.Do(func() { close(stopped) })
		return errors.Join(steeringCloseErrors(writeErr, a.connection.Close()), fault)
	}
	a.send = func() (agent.Observations, error) {
		report("record_bound")
		<-stopped
		return agent.Observations{}, fault
	}
	trial, err := runSteeringTrial(context.Background(), a, o)
	if !errors.Is(err, fault) {
		t.Fatalf("stop error lost: %v", err)
	}
	assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "record_bound", AfterEnd: false}}, nil)
	if len(trial.Snapshot.Evidence) != 1 {
		t.Fatalf("the stop's own effects added a row: %+v", trial.Snapshot.Evidence)
	}
}
