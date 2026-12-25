//go:build scripted

package main_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"io"
	"net"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/scripted"
	steeringdecision "github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type trialAgent struct {
	agent.Agent
	launched func()
	stops    atomic.Int32
	options  agent.LaunchOptions
	scenario string
}

func (a *trialAgent) Launch(ctx context.Context, options agent.LaunchOptions) (agent.SessionReport, error) {
	a.options = options
	if a.scenario == "wrong_token" || a.scenario == "other_trial_token" || a.scenario == "wrong_build" {
		h := gatewaywire.Hello{Token: options.Token, BuildID: options.BuildID, Version: 1}
		if a.scenario == "wrong_build" {
			h.BuildID = "other_build"
		} else {
			h.Token = "synthetic_" + a.scenario
		}
		if err := trialHello(ctx, options, h); err != nil {
			return agent.SessionReport{}, err
		}
	}
	report, err := a.Agent.Launch(ctx, options)
	if err == nil && a.scenario == "reconnect_before_prompt" {
		err = trialHello(ctx, options, gatewaywire.Hello{Token: options.Token, BuildID: options.BuildID, Version: 1})
	}
	if a.scenario == "credential_stderr_before" {
		options.Observe([]byte("synthetic Claude credential on standard error"))
	}
	a.launched()
	return report, err
}
func (a *trialAgent) Stop() error { a.stops.Add(1); return a.Agent.Stop() }

func trialHello(ctx context.Context, options agent.LaunchOptions, h gatewaywire.Hello) (err error) {
	c, err := (&net.Dialer{}).DialContext(ctx, "unix", options.Socket)
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, c.Close()) }()
	if err := c.SetDeadline(time.Now().Add(5 * time.Second)); err != nil {
		return err
	}
	if err := gatewaywire.WriteHello(c, h, options.FrameBytes); err != nil {
		return err
	}
	var b [1]byte
	_, err = c.Read(b[:])
	if errors.Is(err, io.EOF) {
		return nil
	}
	return err
}
func (a *trialAgent) Send(ctx context.Context, text string) (agent.Observations, error) {
	if a.scenario == "reconnect_after_prompt" {
		o := a.options
		if err := trialHello(ctx, o, gatewaywire.Hello{Token: o.Token, BuildID: o.BuildID, Version: 1}); err != nil {
			return agent.Observations{}, err
		}
	}
	return a.Agent.Send(ctx, text)
}

func TestSteeringTrial(t *testing.T) {
	binary := formtest.BuildLiveFromManifest(t, kitpath.Steering+"/subjects/steer-forms.json", "steering")
	workspace, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := workspace.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	}()
	copy, err := workspace.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := workspace.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, fixture, false)
	sink := &steeringObservations{}
	process := startSteeringRelay(t, api.URL, sink, []relaywire.Credential{{Env: "LIVE_SUBJECT_API_KEY", Location: "header", Name: "X-API-Key", Values: []string{fixture.Credential.Key}}})
	adapter := process.callbacks()
	options := pql.SteeringGatewayOptions{Subject: mcp.Options{Workspace: workspace, Copy: copy, Args: []string{"mcp"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}, Environment: unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": fixture.Credential.Key}, Declared: map[string]string{"LIVE_SUBJECT_STEERING": `{}`}}, Relay: adapter, CallsPerStart: 1, ToolCalls: map[string]int{"echo_result": 1}, Server: gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 4096, CallBound: 10 * time.Second, Forwarded: map[string]int{"echo_result": 1}, RefusalText: "unavailable", SubjectGoneText: "gone", SubjectFaultedText: "faulted", PastBoundText: "past bound", ResultTooLargeText: "too large", MethodNotFoundText: "unknown method", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: livemask.New(nil, nil)}}

	subjectData, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	value, ok := strictjson.Read(subjectData, strictjson.Bounds{Bytes: 1 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		t.Fatal("subject JSON")
	}
	subject := liveObject(value)
	steering := liveObject(subject["steering"])
	prompt := liveObject(liveArray(steering["prompts"])[0])
	for _, scenario := range []string{"held", "not_held", "subject_error", "relay_cap", "deferred_tools", "wrong_token", "other_trial_token", "wrong_build", "reconnect_before_prompt", "reconnect_after_prompt", "reconnect_scripted", "gateway_serve_fault", "prompt_mark_engine_fault", "credential_stream_before", "credential_stderr_before", "credential_subject_start_output", "credential_subject_and_relay_after", "credential_relay_before", "credential_relay_after", "credential_session_before", "credential_generated_message", "credential_boundary", "credential_boundary_inflight", "credential_refusal_before", "credential_scan_fault"} {
		t.Run(scenario, func(t *testing.T) {
			fault := scenario == "deferred_tools"
			tool := "echo_result"
			if scenario == "subject_error" {
				tool = "echo_error"
			}
			if scenario == "relay_cap" {
				tool = "write_item"
				for _, value := range liveArray(liveObject(liveObject(subject["live"])["mcp"])["tools"]) {
					entry := liveObject(value)
					if entry["name"] == tool {
						liveObject(entry["calls"])["max"] = strictjson.Number("0")
					}
				}
			}
			options.Server.Forwarded = map[string]int{tool: 1}
			options.Environment.Declared["LIVE_SUBJECT_STEERING"] = `{}`
			if scenario == "relay_cap" {
				options.CallsPerStart = 0
			} else {
				options.CallsPerStart = 1
			}
			data, err := os.ReadFile("../../" + kitpath.Steering + "/cases/case-018/script.json")
			if err != nil {
				t.Fatal(err)
			}
			script, err := scripted.ReadAgentScript(bytes.NewReader(data))
			if err != nil {
				t.Fatal(err)
			}
			if !fault {
				script.Launches[0].Messages[0].Calls[0].Name = tool
				data, err = json.Marshal(script)
				if err != nil {
					t.Fatal(err)
				}
				script, err = scripted.ReadAgentScript(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
			}
			if fault || scenario == "reconnect_scripted" {
				value := "deferred_tools"
				if fault {
					script.Launches[0].Session = &value
				} else {
					script.Launches[0].Launch = "reconnect"
				}
				script.Launches[0].Messages = []scripted.ScriptMessage{}
				script.Launches[0].End = nil
				data, err = json.Marshal(script)
				if err != nil {
					t.Fatal(err)
				}
				script, err = scripted.ReadAgentScript(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
			}

			if scenario == "credential_session_before" || scenario == "credential_generated_message" {
				value := "synthetic-claude-credential"
				if scenario == "credential_session_before" {
					script.Launches[0].ServedModels = []string{value}
				} else {
					script.Launches[0].Messages[0].Model = &value
					script.Launches[0].Messages[0].Calls = []scripted.ScriptCall{}
					script.Launches[0].Messages = append(script.Launches[0].Messages, scripted.ScriptMessage{Calls: []scripted.ScriptCall{{Name: "echo_result", Arguments: json.RawMessage(`{}`)}}, Rejected: []int{}, Unsent: []int{}, Omitted: []int{}})
				}
				data, err = json.Marshal(script)
				if err != nil {
					t.Fatal(err)
				}
				script, err = scripted.ReadAgentScript(bytes.NewReader(data))
				if err != nil {
					t.Fatal(err)
				}
			}
			a, err := scripted.NewAgent(script)
			if err != nil {
				t.Fatal(err)
			}
			var subjects []int
			observedAgent := &trialAgent{Agent: a, scenario: scenario, launched: func() {
				data, err := os.ReadFile(filepath.Join(workspace.Path(), "process.json"))
				if err != nil {
					t.Error(err)
					return
				}
				var publication struct{ Groups []struct{ PID int } }
				if err := json.Unmarshal(data, &publication); err != nil {
					t.Error(err)
					return
				}
				for _, group := range publication.Groups {
					subjects = append(subjects, group.PID)
				}
			}}
			serveFault := errors.New("synthetic gateway serve fault")
			closed := 0
			reportsRead := false
			exchangeStart, refusalStart := len(process.exchanges), len(process.refusals)
			originalClose := options.Relay.Close
			options.Relay.Close = func(ctx context.Context, frame relaywire.Close) error {
				closed++
				err := originalClose(ctx, frame)
				if scenario == "gateway_serve_fault" && closed == 1 {
					return errors.Join(err, serveFault)
				}
				return err
			}
			oldLog, readLogErr := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
			if readLogErr != nil && !errors.Is(readLogErr, os.ErrNotExist) {
				t.Fatal(readLogErr)
			}
			diagnostics, createErr := os.CreateTemp(t.TempDir(), "gateway-stderr-")
			if createErr != nil {
				t.Fatal(createErr)
			}
			originalStderr := os.Stderr
			os.Stderr = diagnostics
			defer func() {
				os.Stderr = originalStderr
				if err := diagnostics.Close(); err != nil {
					t.Error(err)
				}
			}()
			trialContext := context.Background()
			if scenario == "gateway_serve_fault" {
				var cancel context.CancelFunc
				trialContext, cancel = context.WithTimeout(trialContext, 10*time.Second)
				defer cancel()
			}
			markStored := false
			scanStarted, scanRelease, scanDone := make(chan struct{}), make(chan struct{}), make(chan struct{})
			trial, err := pql.RunSteeringTrial(trialContext, observedAgent, pql.SteeringTrialOptions{Gateway: options, Launch: agent.LaunchOptions{Launch: 1, Prompt: "find-listing", BuildID: "synthetic_build"}, CredentialSeen: func(raw string) bool {
				if scenario == "credential_boundary_inflight" && strings.Contains(raw, "synthetic-claude-credential") {
					close(scanStarted)
					<-scanRelease
					return true
				}
				switch scenario {
				case "credential_stream_before":
					return strings.Contains(raw, "protocolVersion")
				case "credential_session_before", "credential_generated_message", "credential_boundary", "credential_refusal_before":
					return strings.Contains(raw, "synthetic-claude-credential")
				case "credential_stderr_before", "credential_relay_before", "credential_relay_after":
					return strings.Contains(raw, "synthetic Claude credential")
				case "credential_subject_and_relay_after":
					return strings.Contains(raw, "live-subject") || strings.Contains(raw, "synthetic Claude credential")
				case "credential_subject_start_output":
					return strings.Contains(raw, "live-subject")
				}
				return false
			}, BeforePromptReports: func(string) ([]relaywire.Exchange, []relaywire.Refusal, []bool) {
				if scenario == "credential_scan_fault" {
					return []relaywire.Exchange{{Request: json.RawMessage(`{"body":false}`)}}, nil, nil
				}
				if scenario == "credential_refusal_before" {
					return nil, []relaywire.Refusal{{Record: json.RawMessage(`{"request":{"headers":{"X-Test":["synthetic-claude-credential"]},"body":""}}`)}}, nil
				}
				if scenario == "credential_relay_before" {
					return []relaywire.Exchange{{Class: "answered", Attribution: json.RawMessage(`{"closed":"completed"}`), Response: json.RawMessage(`{"headers":{"X-Test":["synthetic Claude credential"]}}`)}}, nil, nil
				}
				return nil, nil, nil
			}, StorePromptSent: func() error { markStored = true; return nil }, BeforeSend: func(agent.SessionReport) error {
				if scenario == "credential_boundary_inflight" {
					go func() { defer close(scanDone); observedAgent.options.Observe([]byte("synthetic-claude-credential")) }()
					<-scanStarted
					go func() { time.Sleep(50 * time.Millisecond); close(scanRelease) }()
				}
				if scenario == "credential_boundary" {
					observedAgent.options.Observe([]byte("synthetic-claude-credential"))
				}
				if scenario == "prompt_mark_engine_fault" {
					return serveFault
				}
				return nil
			}, Prompt: prompt, Steering: steering, Live: liveObject(subject["live"]), Reports: func(segment string) ([]relaywire.Exchange, []relaywire.Refusal, []bool) {
				reportsRead = true
				if scenario == "credential_relay_after" || scenario == "credential_subject_and_relay_after" {
					return []relaywire.Exchange{{Class: "answered", Attribution: json.RawMessage(`{"closed":"completed"}`), Response: json.RawMessage(`{"headers":{"X-Test":["synthetic Claude credential"]}}`)}}, nil, nil
				}
				if len(segment) != 16 || closed == 0 {
					t.Error("reports read before trial windows closed")
				}
				return append([]relaywire.Exchange(nil), process.exchanges[exchangeStart:]...), append([]relaywire.Refusal(nil), process.refusals[refusalStart:]...), nil
			}})
			if scenario == "credential_boundary_inflight" {
				<-scanDone
			}
			os.Stderr = originalStderr
			diagnosticBytes, diagnosticErr := os.ReadFile(diagnostics.Name())
			if diagnosticErr != nil {
				t.Fatal(diagnosticErr)
			}
			expectedDiagnostic := ""
			if scenario == "wrong_token" || scenario == "other_trial_token" {
				expectedDiagnostic = "gateway launch token: trial token mismatch\n"
			}
			if scenario == "wrong_build" {
				expectedDiagnostic = "gateway launch build: helper build mismatch\n"
			}
			if string(diagnosticBytes) != expectedDiagnostic {
				t.Fatalf("refusal diagnostic = %q, want %q", diagnosticBytes, expectedDiagnostic)
			}
			options.Relay.Close = originalClose
			processData, readErr := os.ReadFile(filepath.Join(workspace.Path(), "process.json"))
			if readErr != nil {
				t.Fatal(readErr)
			}
			var publication struct{ Groups []struct{ PID int } }
			if err := json.Unmarshal(processData, &publication); err != nil {
				t.Fatal(err)
			}
			wantStops := int32(1)
			if scenario == "credential_generated_message" || scenario == "reconnect_after_prompt" || scenario == "gateway_serve_fault" {
				wantStops = 2
			}
			if got := observedAgent.stops.Load(); got != wantStops {
				t.Errorf("agent stops=%d want %d", got, wantStops)
			}

			if len(subjects) != 1 {
				t.Fatalf("no subject process observed: %v", subjects)
			}
			for _, pid := range subjects {
				exited, err := throwaway.ProcessExited(pid)
				if !errors.Is(err, os.ErrNotExist) && (err != nil || !exited) {
					t.Errorf("subject process running: %v %v", exited, err)
				}
			}
			if len(publication.Groups) != 0 {
				t.Errorf("subject process still registered: %s", processData)
			}
			if scenario == "credential_scan_fault" {
				var launch *agent.LaunchFailure
				if err == nil || errors.As(err, &launch) || trial.Observations.End != "" {
					t.Fatalf("undecodable relay report: err=%v observations=%+v", err, trial.Observations)
				}
				return
			}
			if scenario == "credential_boundary_inflight" || scenario == "credential_boundary" || scenario == "credential_refusal_before" || scenario == "credential_stream_before" || scenario == "credential_stderr_before" || scenario == "credential_relay_before" || scenario == "credential_session_before" {
				var failure *agent.LaunchFailure
				if !errors.As(err, &failure) || failure.Row != "launch_isolation" || trial.Observations.Text != "" || markStored {
					t.Fatalf("credential before prompt: error=%v observations=%+v mark_stored=%v", err, trial.Observations, markStored)
				}
				return
			}
			if scenario == "credential_generated_message" {
				if !slices.ContainsFunc(trial.Snapshot.Evidence, func(e steeringdecision.RowEvidence) bool { return e.Row == "claude_credential_seen" }) || trial.Snapshot.End != "harness_stop" || len(trial.Journal) != 0 {
					t.Fatalf("generated credential did not stop trial: error=%v observations=%+v journal=%+v", err, trial.Observations, trial.Journal)
				}
				return
			}
			if scenario == "credential_subject_start_output" || scenario == "credential_relay_after" || scenario == "credential_subject_and_relay_after" {

				facts, e := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
				if e != nil {
					t.Fatal(e)
				}
				decision, e := steeringdecision.DecideTrial(facts)
				if e != nil || decision.End != "result" || decision.ErroredRow == nil || *decision.ErroredRow != "claude_credential_seen" {
					t.Fatalf("stored-output credential after end: %v %+v", e, decision)
				}
				if err != nil || !slices.ContainsFunc(trial.Snapshot.Evidence, func(e steeringdecision.RowEvidence) bool { return e.Row == "claude_credential_seen" }) {
					t.Fatalf("pre-prompt subject output not scanned after trial: %v %+v", err, trial.Observations)
				}
				return
			}
			if scenario == "prompt_mark_engine_fault" {
				var launchFailure *agent.LaunchFailure
				if !errors.Is(err, serveFault) || errors.As(err, &launchFailure) || trial.Observations.Text != "" {
					t.Fatalf("prompt mark engine fault: %v observations=%+v", err, trial.Observations)
				}
				return
			}
			if scenario == "gateway_serve_fault" {
				if !errors.Is(err, serveFault) {
					t.Fatalf("serve fault lost: %v", err)
				}
				if trialContext.Err() != nil {
					t.Fatalf("gateway serve failure left agent read blocked: %v", trialContext.Err())
				}
				if len(trial.Journal) != 1 || trial.Journal[0].Tool != "echo_result" || trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0 {
					t.Fatalf("serve fault lost completed call: %+v", trial.Journal)
				}
				return
			}
			if scenario == "reconnect_before_prompt" || scenario == "reconnect_after_prompt" || scenario == "reconnect_scripted" {
				var failure *agent.LaunchFailure
				if scenario == "reconnect_before_prompt" || scenario == "reconnect_scripted" {
					if !errors.As(err, &failure) || failure.Row != "launch_helper" {
						t.Fatalf("before prompt reconnect row: %v", err)
					}
					if failure.Cost == nil {
						t.Fatal("launch reconnect lost reported cost: missing, want 0.1")
					}
					if *failure.Cost != "0.1" {
						t.Fatalf("launch reconnect cost = %s, want 0.1", *failure.Cost)
					}
					if trial.Observations.Text != "" {
						t.Fatal("prompt sent after launch reconnect")
					}
				} else {
					var reconnect *gateway.HarnessError
					if !errors.As(err, &reconnect) || errors.As(err, &failure) {
						t.Fatalf("after prompt reconnect must be gateway failure: %v", err)
					}
				}
				if len(trial.Journal) != 0 {
					t.Fatalf("reconnect entered tool journal: %+v", trial.Journal)
				}
				return
			}
			if fault {
				failure, concrete := err.(*agent.LaunchFailure)
				if !concrete || failure.Row != "launch_isolation" {
					t.Fatalf("launch failure: %v", err)
				}
				if closed != 1 {
					t.Fatalf("lifetime not stopped: closes=%d", closed)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			if trial.Observations.Text != "The request below comes from a user of this service. Use the tools available in this session to handle it.\n\nCall echo_result." {
				t.Fatalf("framing: %q", trial.Observations.Text)
			}
			if trial.Observations.End != "result" || trial.Observations.Cost == nil || *trial.Observations.Cost != "0.1" {
				t.Fatalf("end and cost: %+v", trial.Observations)
			}
			if len(trial.Session.Servers) != 1 || trial.Session.Servers[0].Status != "connected" {
				t.Fatalf("session: %+v", trial.Session)
			}
			if !reportsRead || len(trial.Exchanges) != 0 || (scenario != "relay_cap" && len(trial.Refusals) != 0) {
				t.Fatalf("relay exchanges: %+v", trial.Exchanges)
			}
			if len(trial.Journal) != 1 || trial.Journal[0].Outcome != "forwarded" || len(trial.Journal[0].Result) == 0 {
				t.Fatalf("forwarded journal: %+v", trial.Journal)
			}
			if len(trial.Observations.Calls) != 1 || len(trial.Observations.Calls[0].Reply) == 0 {
				t.Fatalf("answered calls: %+v", trial.Observations.Calls)
			}
			acceptable := []string{tool}
			if scenario == "not_held" {
				acceptable = []string{"echo_error"}
			}
			facts, err := pql.SteeringTrialFacts(trial, []string{"echo_result", "echo_error", "write_item"}, acceptable, nil, options.Server.Masker, trialArgumentMasker(t, options.Server.Masker))
			if err != nil {
				t.Fatal(err)
			}
			decision, err := steeringdecision.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			want := "held"
			if scenario == "not_held" {
				want = "not_held"
			}
			if decision.Outcome != want || decision.ErroredRow != nil || decision.End != "result" || len(decision.Calls) != 1 || decision.FirstCall == nil || *decision.FirstCall != 0 {
				t.Fatalf("decision: %+v", decision)
			}
			if scenario == "subject_error" && (len(decision.Events) != 1 || decision.Events[0].Row != "subject_error" || decision.Events[0].Call == nil || *decision.Events[0].Call != 0) {
				t.Fatalf("subject error: %+v", decision.Events)
			}
			if scenario == "relay_cap" {
				found := false
				for _, event := range decision.Events {
					if event.Row == "relay_refused" && event.Call != nil && *event.Call == 0 {
						found = true
					}
				}
				if len(trial.Refusals) != 1 || !found {
					t.Fatalf("relay cap: %+v", decision)
				}
			}

			log, err := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(log, []byte(`"name":"`+tool+`"`))-bytes.Count(oldLog, []byte(`"name":"`+tool+`"`)) != 1 {
				t.Fatalf("subject call log: %s", log)
			}
			if closed != 2 {
				t.Fatalf("windows not stopped: %d", closed)
			}
		})
	}
	process.stop()
	exited, err := throwaway.ProcessExited(process.process.Pid)
	if !errors.Is(err, os.ErrNotExist) && (err != nil || !exited) {
		t.Fatalf("relay process running: %v %v", exited, err)
	}
}
