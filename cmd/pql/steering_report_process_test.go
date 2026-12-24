//go:build scripted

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
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type reportTrialAgent struct {
	agent.Agent
	before  func()
	during  func()
	stopped chan struct{}
	once    sync.Once
}

func (a *reportTrialAgent) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	r, err := a.Agent.Launch(ctx, o)
	if err == nil && a.before != nil {
		a.before()
	}
	return r, err
}
func (a *reportTrialAgent) Send(ctx context.Context, text string) (agent.Observations, error) {
	if a.during == nil {
		return a.Agent.Send(ctx, text)
	}
	a.during()
	select {
	case <-a.stopped:
		return agent.Observations{End: "harness_stop"}, nil
	case <-ctx.Done():
		return agent.Observations{}, ctx.Err()
	}
}
func (a *reportTrialAgent) Stop() error {
	a.once.Do(func() { close(a.stopped) })
	return a.Agent.Stop()
}

func TestSteeringReportScenario(t *testing.T) {
	scenario := os.Getenv("PQL_REPORT_SCENARIO")
	if scenario == "" {
		t.Skip("subprocess fixture")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	w, err := throwaway.BeginAt(filepath.Join(os.Getenv("PQL_REPORT_WORK"), "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	masker := livemask.New(nil, nil)
	capture, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: masker, DisableSetBound: true, SteeringTransient: true})
	if err != nil {
		t.Fatal(err)
	}
	cfg := relaywire.Config{Mode: "live", Origin: os.Getenv("PQL_REPORT_API"), BasePath: "/api", Prefix: strings.Repeat("a", 32), Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(10 * time.Second), MaxHeaderBytes: 65536}}
	source := &liveCommandSource{config: cfg, store: capture, steeringStore: capture, conformanceClosed: true, identity: make(chan *relaywire.EngineResult, 1)}
	source.relay, err = unconfined.StartSteeringRelay(ctx, checked, cfg, time.Now(), source, &livemask.Adapter{Masker: masker})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		stopCtx, stopCancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer stopCancel()
		if _, err := source.relay.Stop(stopCtx); err != nil && scenario != "relay_between" {
			t.Error(err)
		}
	}()
	if err := source.relay.EngineRequest(relaywire.EngineRequest{ID: "identity", Request: json.RawMessage(`{"identity":true}`)}); err != nil {
		t.Fatal(err)
	}
	select {
	case <-source.identity:
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
	if scenario == "relay_between" {
		o := loggedTrialOptions(t)
		o.WatchCauses = source.watchSteeringCauses
		stopped := make(chan struct{})
		var once sync.Once
		a := &loggedTrialAgent{stop: func() error { once.Do(func() { close(stopped) }); return nil }}
		a.send = func() (agent.Observations, error) {
			endCtx, endCancel := context.WithCancel(context.Background())
			endCancel()
			if _, err := source.relay.Stop(endCtx); err == nil {
				t.Error("ended relay has no error")
			}
			select {
			case <-stopped:
			case <-ctx.Done():
				t.Error("relay end did not stop the idle trial")
			}
			return agent.Observations{End: "result"}, nil
		}
		trial, err := runSteeringTrial(ctx, a, o)
		if err != nil {
			t.Fatal(err)
		}
		assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: "relay_failure", AfterEnd: false}}, nil)
		if len(trial.Journal) != 0 {
			t.Fatalf("idle trial sent a call: %+v", trial.Journal)
		}
		return
	}
	copy, err := w.StageLive(os.Getenv("PQL_REPORT_SUBJECT"), true, filepath.Dir(os.Getenv("PQL_REPORT_SUBJECT")))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/script.json")
	if err != nil {
		t.Fatal(err)
	}
	script, err := scripted.ReadAgentScript(strings.NewReader(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	base, err := scripted.NewAgent(script)
	if err != nil {
		t.Fatal(err)
	}
	a := &reportTrialAgent{Agent: base, stopped: make(chan struct{})}
	relay := source.steeringRelayCallbacks(unconfined.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`)})
	var segment string
	open := relay.OpenReady
	relay.OpenReady = func(f relaywire.Open) error { segment = f.Segment; return open(f) }
	requestDone := make(chan error, 1)
	doRequest := func() (err error) {
		c, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", source.relay.Port()), time.Second)
		if err != nil {
			return err
		}
		defer func() { err = errors.Join(err, c.Close()) }()
		if err := c.SetDeadline(time.Now().Add(10 * time.Second)); err != nil {
			return err
		}
		path := "hold"
		if scenario == "refusal_after" {
			path = "../outside"
		}
		if _, err := fmt.Fprintf(c, "GET /%s/%s/api/%s HTTP/1.1\r\nHost: 127.0.0.1:%d\r\nX-Claude: synthetic-Claude-credential\r\nConnection: close\r\n\r\n", cfg.Prefix, segment, path, source.relay.Port()); err != nil {
			return err
		}
		_, err = io.Copy(io.Discard, c)
		return err
	}
	request := func() { requestDone <- doRequest() }
	if scenario == "before" {
		a.before = func() {
			go request()
			for {
				if _, err := os.Stat(filepath.Join(os.Getenv("PQL_REPORT_WORK"), "arrived")); err == nil {
					break
				}
				select {
				case <-ctx.Done():
					t.Fatal(ctx.Err())
				case <-time.After(time.Millisecond):
				}
			}
		}
	} else {
		a.during = func() { go request() }
	}
	options := steeringGatewayOptions{Subject: mcp.Options{Workspace: w, Copy: copy, Args: []string{"mcp"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}, Environment: unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", Declared: map[string]string{"LIVE_SUBJECT_STEERING": "{}"}}, Relay: relay, CallsPerStart: 4, Server: gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 4096, CallBound: 10 * time.Second, Forwarded: map[string]int{"echo_result": 1}, RefusalText: "unavailable", SubjectGoneText: "gone", SubjectFaultedText: "faulted", PastBoundText: "late", ResultTooLargeText: "large", MethodNotFoundText: "unknown", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"synthetic","version":"1"}`), Masker: masker}}
	barrier := func(ctx context.Context, segment string) error {
		if scenario == "before" {
			go func() {
				time.Sleep(50 * time.Millisecond)
				if err := os.WriteFile(filepath.Join(os.Getenv("PQL_REPORT_WORK"), "release"), nil, 0600); err != nil {
					t.Error(err)
				}
			}()
		}
		return source.steeringReportBarrier(ctx, segment)
	}
	trial, err := runSteeringTrial(ctx, a, steeringTrialOptions{Gateway: options, Launch: agent.LaunchOptions{Prompt: "find-listing", BuildID: "synthetic_build"}, Prompt: strictjson.Object{"text": "find listing"}, Live: strictjson.Object{}, CredentialSeen: func(s string) bool { return strings.Contains(s, "synthetic-Claude-credential") }, ReportBarrier: barrier, WatchReports: source.watchSteeringReports, BeforePromptReports: source.steeringReports, Reports: source.steeringReports})
	if scenario == "before" {
		var launch *agent.LaunchFailure
		if !errors.As(err, &launch) || launch.Row != "launch_isolation" || trial.Observations.End != "" {
			t.Fatalf("in-flight pre-prompt report: error=%v observations=%+v", err, trial.Observations)
		}
	} else if err != nil || !slices.ContainsFunc(trial.Snapshot.Evidence, func(e steering.RowEvidence) bool { return e.Row == "claude_credential_seen" && !e.AfterEnd }) || trial.Observations.End != "harness_stop" {
		t.Fatalf("arriving report did not stop agent: error=%v observations=%+v after_end=%v", err, trial.Observations, trial.Snapshot.Evidence)
	}
	select {
	case err := <-requestDone:
		if err != nil {
			t.Error(err)
		}
	case <-ctx.Done():
		t.Error("request remained running")
	}
}
