package main

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type detachedRunSink struct{ *liveCommandSource }

func (s detachedRunSink) Observe(f relaywire.Frame) error {
	if result, ok := f.(*relaywire.EngineResult); ok && result.ID == "detach" {
		return s.relay.CloseCall(context.Background(), relaywire.Close{Invocation: "trial:detached:call:1", Segment: "detached", Window: "detached"})
	}
	return s.liveCommandSource.Observe(f)
}

type detachedHomeGuard struct{}

func (detachedHomeGuard) Changes() ([]string, error) { return nil, nil }

func TestSteeringDetachedRun(t *testing.T) {
	binary := liveFaultFixture(t)
	t.Setenv("PQL_DETACHED_RUN", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary, "-test.run=^TestSteeringDetachedScenario$", "-test.v")
	cmd.Env = os.Environ()
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("detached run: %v\n%s", err, out)
	}
}
func TestSteeringDetachedScenario(t *testing.T) {
	if os.Getenv("PQL_DETACHED_RUN") != "1" {
		t.Skip("subprocess fixture")
	}
	o := loggedTrialOptions(t)
	w := o.Gateway.Subject.Workspace
	cfg := relaywire.Config{Mode: "live", Origin: "http://127.0.0.1:1", BasePath: "/detached_unknown", Prefix: strings.Repeat("a", 32), Bounds: relaywire.Bounds{ExchangeBytes: 1 << 20, ExchangeNanoseconds: int64(time.Second), MaxHeaderBytes: 65536}}
	source := &liveCommandSource{config: cfg, conformanceClosed: true, mcpCopy: o.Gateway.Subject.Copy, streamMasker: record.NewMasker(nil, nil)}
	source.streamMasker.SetLive(livemask.New(nil, nil))
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	source.relay, err = unconfined.StartSteeringRelay(ctx, checked, cfg, time.Now(), detachedRunSink{source}, &livemask.Adapter{Masker: source.streamMasker.Live()})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := source.relay.Abort(); err != nil {
			t.Error(err)
		}
	}()
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
	if err != nil {
		t.Fatal(err)
	}
	const path = "/synthetic/subject.json"
	sf := subject.File{"steering": strictjson.Object{"model": "synthetic-model", "prompts": strictjson.Array{strictjson.Object{"name": "request", "text": "synthetic request", "acceptable": strictjson.Array{"echo_result"}, "forbidden": strictjson.Array{}, "declared_count": strictjson.Number("16")}}}, "live": strictjson.Object{"base_url": strictjson.Object{"env": "LIVE_SUBJECT_BASE_URL"}, "env": strictjson.Object{"LIVE_SUBJECT_STEERING": "{}"}, "mcp": strictjson.Object{"args": strictjson.Array{"mcp"}, "revision": "2025-11-25", "start_budget_seconds": strictjson.Number("10"), "tools": strictjson.Array{strictjson.Object{"name": "echo_result", "remote_effect": "none"}}}}}
	p := grade.Planned{Subject: sf, StatedPlan: strictjson.Object{"steering": strictjson.Object{"per_trial_worst_case": "1"}}}
	a := &loggedTrialAgent{}
	a.send = func() (agent.Observations, error) {
		f := relaywire.Open{Invocation: "trial:detached:call:1", Segment: "detached", Window: "detached", SteeringTool: true}
		if err := source.openReady(f, unconfined.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`)}); err != nil {
			return agent.Observations{}, err
		}
		if err := source.relay.EngineRequest(relaywire.EngineRequest{ID: "detach", Request: json.RawMessage(`{}`)}); err != nil {
			return agent.Observations{}, err
		}
		select {
		case <-source.relay.Faulted():
			return agent.Observations{}, source.relay.Err()
		case <-ctx.Done():
			return agent.Observations{}, ctx.Err()
		}
	}
	old := steeringAgentFactory
	steeringAgentFactory = func([]byte) (steeringAgentDescription, error) {
		return steeringAgentDescription{Agent: a, Name: "scripted", Tier: "scripted", BuildID: "synthetic-build", RawSampling: json.RawMessage(`{}`), Sampling: strictjson.Object{}, Transcript: func(int, steeringTrial) ([]store.TranscriptLine, error) { return nil, nil }}, nil
	}
	defer func() { steeringAgentFactory = old }()
	// First run records discovery; the next run reaches the trial.
	if _, err := runSteering(commandOptions{}, p, w, source, trials, path, store.Recovery{}, func() (grade.LiveHomeGuard, error) { return detachedHomeGuard{}, nil }, nil); err != nil {
		t.Fatal(err)
	}
	result, err := runSteering(commandOptions{}, p, w, source, trials, path, store.Recovery{}, func() (grade.LiveHomeGuard, error) { return detachedHomeGuard{}, nil }, nil)
	if !isSteeringEngineFault(err) {
		t.Errorf("detached close lost engine fault: %v", err)
	}
	if err == nil || strings.Count(err.Error(), "unknown relay invocation") != 1 {
		t.Errorf("cause must occur once: %v", err)
	}
	launches, readErr := trials.Launches(path)
	if readErr != nil {
		t.Fatal(readErr)
	}
	if len(launches) != 1 {
		t.Errorf("launches=%d error=%v", len(launches), err)
	}
	if len(result.Added) != 0 {
		t.Errorf("fault added trials: %+v", result.Added)
	}
	if _, e := trials.ReadObservation(path, 1); !errors.Is(e, os.ErrNotExist) {
		t.Errorf("fault stored observation: %v", e)
	}
	if _, e := trials.ReadTranscript(path, 1); !errors.Is(e, os.ErrNotExist) {
		t.Errorf("fault stored transcript: %v", e)
	}
}
