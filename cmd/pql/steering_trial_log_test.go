package main

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"os"
	"path/filepath"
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
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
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

func assertLoggedTrial(t *testing.T, trial steeringTrial, end, row string, late bool, cost *string) {
	t.Helper()
	if trial.Snapshot.End != end || (trial.Snapshot.Cost == nil) != (cost == nil) || cost != nil && *trial.Snapshot.Cost != *cost {
		t.Fatalf("end and cost: %+v; want %s cost %v", trial.Snapshot, end, cost)
	}
	for _, e := range trial.Snapshot.Evidence {
		if e.Row == row {
			if e.AfterEnd != late {
				t.Fatalf("row timing: %+v", e)
			}
			return
		}
	}
	t.Fatalf("missing row %s: %+v", row, trial.Snapshot)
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
				assertLoggedTrial(t, trial, end, row, late, wantCost)
				facts, factErr := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil))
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
			assertLoggedTrial(t, trial, "result", row, true, &cost)
			facts, err := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil))
			if err != nil {
				t.Fatal(err)
			}
			if facts.End != "result" || len(facts.Evidence) != 1 || !facts.Evidence[0].AfterEnd {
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
	assertLoggedTrial(t, trial, "harness_stop", "model_service", false, nil)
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
	assertLoggedTrial(t, trial, "no_result", "transcript_truncated", true, nil)
	facts, factErr := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil))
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
	assertLoggedTrial(t, trial, "harness_stop", "claude_credential_seen", false, nil)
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
	facts, err := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil))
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
	assertLoggedTrial(t, trial, "result", "claude_credential_seen", true, &cost)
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
	assertLoggedTrial(t, trial, "result", "gateway_failure", true, &cost)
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
			trial, _ := runSteeringTrial(context.Background(), a, o)
			end := "harness_stop"
			var reported *string
			if late {
				end = "result"
				reported = &cost
			}
			assertLoggedTrial(t, trial, end, "gateway_failure", late, reported)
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
			assertLoggedTrial(t, trial, end, "gateway_failure", result, reported)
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
