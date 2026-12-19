package main

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

// LS30: credentials in either pipe, including omitted bytes, error the trial.
func TestSteeringClaudeCredentialWiring(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "stream")
	suitebuild.Build(t, "cmd/pql/testdata/claude-stream", "", binary)
	for _, name := range []string{"SplitStderr", "OmittedBeforeResult", "CredentialAfterResult", "Unterminated"} {
		t.Run(name, func(t *testing.T) {
			o := loggedTrialOptions(t)
			f := newClaudeLaunchFixture(t, binary, binary, "serve", nil, 60*time.Second)
			f.agent.arguments = []string{"__pql_gateway"}
			stream := claudeResultLine
			meta := map[string]any{"trial": true, "stream_end": "exit"}
			if name == "SplitStderr" {
				// A newline is part of the approved value. Per-line scanning cannot
				// recognize it across writes; the stderr window must do so.
				credential := "synthetic-claude\ncredential"
				a := f.agent
				*a = *newSteeringClaude(a.copy, a.model, a.command, a.arguments, credential, a.credentialEnv, a.workspace, 60*time.Second)
				meta["stderr"] = credential
				meta["stderr_split"] = true
			} else {
				// LS32's 64 MiB bound, spelled independently of the implementation.
				line := strings.Repeat("x", (64<<20)+2) + "synthetic-claude-credential\n"
				if name == "OmittedBeforeResult" {
					stream = line + stream
				} else {
					// The omitted-tail row writes its credential before any result.
					// This row independently checks evidence after the fixed end,
					// without requiring 64 MiB to fit in the TERM grace.
					stream += "synthetic-claude-credential\n"
				}
			}
			if name == "Unterminated" {
				stream = "synthetic-claude-credential"
				meta["stream_end"] = "never"
			}
			raw, err := json.Marshal(meta)
			if err != nil {
				t.Fatal(err)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), raw, 0600)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
			o.BeforeAgent = func(g *steeringGateway) error {
				frozen, names, err := steeringServed(g, time.Now())
				if err != nil {
					return err
				}
				var served struct {
					Instructions any `json:"instructions"`
				}
				if err = json.Unmarshal(frozen.Served, &served); err != nil {
					return err
				}
				var tools, mcpTools []map[string]any
				for _, name := range names {
					tools = append(tools, map[string]any{"name": name})
					mcpTools = append(mcpTools, map[string]any{"name": "mcp__service__" + name, "serverName": "service", "tokens": 100})
				}
				instructions := []any{}
				if served.Instructions != nil {
					instructions = append(instructions, map[string]any{"serverName": "service"})
				}
				status := map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": "connected", "tools": tools}}}
				usage := map[string]any{"toolSearch": map[string]any{"enabled": false}, "mcpTools": mcpTools, "categories": []any{map[string]any{"id": "mcp_tools", "tokens": 100 * len(tools)}}, "agents": []any{}, "memoryFiles": []any{}, "mcpInstructions": instructions}
				var replies strings.Builder
				for i, body := range []any{json.RawMessage(launchInitialize), status, usage} {
					raw, err := json.Marshal(map[string]any{"request": []string{"initialize", "mcp_status", "get_context_usage"}[i], "response": map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "response": body}}})
					if err != nil {
						return err
					}
					replies.Write(raw)
					replies.WriteByte('\n')
				}
				writeClaudeLaunchFile(t, filepath.Join(f.capture, "control.jsonl"), []byte(replies.String()), 0600)
				return nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
			defer cancel()
			started := time.Now()
			trial, err := runSteeringTrial(ctx, f.agent, o)
			if err != nil {
				t.Fatal(err)
			}
			if name == "Unterminated" && time.Since(started) > 10*time.Second {
				t.Fatal("unterminated credential waited for the trial timeout")
			}
			if name == "OmittedBeforeResult" && trial.Snapshot.End != "harness_stop" {
				t.Fatalf("omitted credential end: %+v", trial.Snapshot)
			}
			found := false
			for _, e := range trial.Snapshot.Evidence {
				if e.Row == "claude_credential_seen" {
					found = true
					if name == "CredentialAfterResult" && (!e.AfterEnd || trial.Snapshot.End != "result") {
						t.Fatalf("late credential changed fixed end: %+v", trial.Snapshot)
					}
				}
			}
			if !found {
				t.Fatalf("credential evidence missing: %+v", trial.Snapshot)
			}
			facts, err := steeringTrialFacts(trial, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
			if err != nil {
				t.Fatal(err)
			}
			decision, err := steering.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			if decision.ErroredRow == nil || *decision.ErroredRow != "claude_credential_seen" || decision.Outcome != "not_held" {
				t.Fatalf("credential trial decision=%+v", decision)
			}
			f.cleaned(t)
		})
	}
}
