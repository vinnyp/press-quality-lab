package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringClaudeFixedOutput(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	assistant := `{"type":"assistant","message":{"id":"first","model":"synthetic-model","content":[]}}` + "\n"
	later := `{"type":"assistant","message":{"id":"later","model":"later-model","content":[{"type":"tool_use","id":"later","name":"mcp__service__read","input":{}}]}}` + "\n"
	for _, row := range []struct {
		name, stream, stderr, end, evidence string
		models                              int
	}{
		{"Result", assistant + claudeResultLine + later, "", "result", "", 1},
		{"Usage", assistant + `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}` + "\n" + later + claudeResultLine, "", "harness_stop", "usage_limit", 1},
		{"Permission", `{"type":"system","subtype":"init","permissionMode":"dontAsk"}` + "\n" + later + claudeResultLine, "", "harness_stop", "permission_mode", 0},
		{"CredentialLine", assistant + strings.Replace(later, "later-model", "synthetic-claude-credential", 1) + claudeResultLine, "", "harness_stop", "claude_credential_seen", 1},
		{"CredentialAfterResult", assistant + claudeResultLine + strings.Replace(later, "later-model", "synthetic-claude-credential", 1), "", "result", "claude_credential_seen", 1},
		{"CredentialOmitted", assistant + strings.Repeat("x", (64<<20)+2) + "synthetic-claude-credential\n" + claudeResultLine, "", "harness_stop", "claude_credential_seen", 1},
		{"GatewayExit", "", "synthetic-gateway-stop", "harness_stop", "gateway_failure", 0},
		{"GatewayStop", assistant + later + claudeResultLine, "", "harness_stop", "gateway_failure", 0},
		{"CredentialStderr", "", "synthetic-claude-credential", "harness_stop", "claude_credential_seen", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			timeout := time.Second
			if row.name == "CredentialOmitted" {
				timeout = 60 * time.Second
			}
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, timeout)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(row.stream), 0600)
			// Scan the omitted tail before any result starts the TERM grace.
			// CredentialAfterResult separately covers evidence after the fixed end.
			streamEnd := "exit"
			meta, err := json.Marshal(map[string]any{"stream_end": streamEnd, "stderr": row.stderr})
			if err != nil {
				t.Fatal(err)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
			log := steering.NewTrialLog()
			f.agent.fixedEnd = func() string { return log.Snapshot().End }
			f.agent.streamStop = func(row string) {
				if e := log.ReportEvidence(row); e != nil {
					t.Error(e)
				}
			}
			f.agent.credentialFound = func() {
				if e := log.ReportEvidence("claude_credential_seen"); e != nil {
					t.Error(e)
				}
			}
			observedCredential := 0
			f.options.Observe = func(raw []byte) {
				if strings.Contains(string(raw), "synthetic-claude-credential") {
					observedCredential++
				}
				if row.name == "GatewayExit" && strings.Contains(string(raw), "synthetic-gateway-stop") {
					if e := log.ReportEvidence("gateway_failure"); e != nil {
						t.Error(e)
					}
				}
				if f.agent.ContainsClaudeCredential(string(raw)) {
					if e := log.ReportEvidence("claude_credential_seen"); e != nil {
						t.Error(e)
					}
				}
			}
			f.options.End = func(end string, cost *string) {
				if e := log.AgentEnd(end, cost); e != nil {
					t.Error(e)
				}
			}
			var lines []string
			f.agent.streamObserve = func(channel string, raw []byte) {
				if channel == "stdout" {
					lines = append(lines, string(raw))
					if row.name == "GatewayStop" && strings.Contains(string(raw), `"id":"first"`) {
						if e := log.ReportEvidence("gateway_failure"); e != nil {
							t.Error(e)
						}
					}
				}
			}
			if _, err = f.launch(t); err != nil {
				t.Fatal(err)
			}
			lines = nil
			observedCredential = 0
			if err = log.PromptSent(); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			out, err := f.agent.Send(ctx, "synthetic request")
			if err != nil {
				t.Fatal(err)
			}
			if out.End != row.end || len(out.Models) != row.models || len(out.Calls) != 0 {
				t.Fatalf("end=%s models=%v calls=%v", out.End, out.Models, out.Calls)
			}
			if row.evidence == "claude_credential_seen" || row.evidence == "gateway_failure" {
				snap := log.Snapshot()
				validEvidence := len(snap.Evidence) == 1 && snap.Evidence[0].Row == row.evidence
				if row.name == "CredentialOmitted" && len(snap.Evidence) == 2 {
					validEvidence = snap.Evidence[0].Row == "claude_credential_seen" && snap.Evidence[1].Row == "transcript_truncated" || snap.Evidence[1].Row == "claude_credential_seen" && snap.Evidence[0].Row == "transcript_truncated"
				}
				if snap.End != row.end || !validEvidence {
					t.Fatalf("credential end: %+v", snap)
				}
				if row.name == "CredentialAfterResult" && !snap.Evidence[0].AfterEnd {
					t.Fatal("late credential was not marked after end")
				}
			} else if row.name == "Result" && len(log.Snapshot().Evidence) != 0 {
				t.Fatal("control reported credential")
			} else if strings.Join(out.Evidence, ",") != row.evidence {
				t.Fatalf("rows=%v", out.Evidence)
			}
			if row.name == "CredentialAfterResult" && observedCredential != 1 {
				t.Fatal("late stdout line was not observed")
			}
			if row.name == "Usage" || row.name == "Permission" {
				snap := log.Snapshot()
				if len(snap.Evidence) != 1 || snap.Evidence[0].Row != row.evidence || snap.Evidence[0].AfterEnd {
					t.Fatalf("stop was not recorded before end: %+v", snap)
				}
			}
			if len(lines) == 0 && row.stream != "" {
				t.Fatal("no stream retained")
			}
			for _, line := range lines {
				if strings.Contains(line, `"model":"later-model"`) {
					t.Fatal("line retained after fixed end")
				}
			}
			if row.name == "Usage" && (len(lines) != 2 || !strings.Contains(lines[1], "rate_limit_event")) {
				t.Fatalf("usage boundary lines=%v", lines)
			}
			if (row.name == "CredentialLine" || row.name == "CredentialAfterResult" || row.name == "CredentialOmitted") && len(lines) != 2 {
				t.Fatalf("credential boundary retained %d lines", len(lines))
			}
			f.cleaned(t)
			if row.name == "Result" {
				log = steering.NewTrialLog()
				f.options.Launch++
				if _, err = f.launch(t); err != nil {
					t.Fatal("second launch", err)
				}
				if err = log.PromptSent(); err != nil {
					t.Fatal(err)
				}
				again, sendErr := f.agent.Send(ctx, "second synthetic request")
				if sendErr != nil || again.End != "result" || len(again.Models) != 1 {
					t.Fatalf("second trial: %+v error=%v", again, sendErr)
				}
				f.cleaned(t)
			}
		})
	}
}

type fixedEndDrainer struct {
	*loggedTrialAgent
	drain func()
}

func (a *fixedEndDrainer) Drain() error { a.drain(); return nil }

func TestSteeringArrivalAfterDrainEnd(t *testing.T) {
	base := loggedTrialOptions(t)
	for _, row := range []string{"running", "claude_credential_seen", "permission_mode", "usage_limit", "gateway_failure"} {
		t.Run(row, func(t *testing.T) {
			o := base
			path := withheldSubjectLog(t, &o)
			var report func(string)
			o.WatchCauses = func(f func(string)) func() { report = f; return func() {} }
			inner := &loggedTrialAgent{}
			// Keep the transport alive until the pending arrival finishes. This makes
			// the arrival guard, rather than process cleanup, responsible for withholding.
			inner.stop = func() error { return nil }
			defer func() {
				if inner.connection != nil {
					if e := inner.connection.Close(); e != nil {
						t.Error(e)
					}
				}
			}()
			a := &fixedEndDrainer{loggedTrialAgent: inner, drain: func() {
				if row != "running" {
					report(row)
				}
			}}
			inner.send = func() (agent.Observations, error) {
				return agent.Observations{End: "result"}, withheldTrialCall(inner, `{}`)
			}
			trial, err := runSteeringTrial(context.Background(), a, o)
			if err != nil {
				t.Fatal(err)
			}
			if row == "running" {
				assertWithheldSubjectCalls(t, path, 1)
				if len(trial.Journal) != 1 || len(trial.Arrivals) != 1 {
					t.Fatalf("control journal=%v arrivals=%v", trial.Journal, trial.Arrivals)
				}
			} else {
				assertWithheldSubjectCalls(t, path, 0)
				if len(trial.Journal) != 0 || len(trial.Arrivals) != 0 {
					t.Fatalf("ended arrival recorded: journal=%v arrivals=%v", trial.Journal, trial.Arrivals)
				}
				assertLoggedTrial(t, trial, "harness_stop", []steering.RowEvidence{{Row: row}}, nil)
			}
		})
	}
}
