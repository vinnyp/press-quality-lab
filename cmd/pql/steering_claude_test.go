package main

import (
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

const launchInitialize = `{"commands":[],"output_style":"default","current_permission_mode":"default","models":[{"resolvedModel":"synthetic-model"}]}`
const launchStatus = `{"mcpServers":[{"name":"service","status":"connected","tools":[{"name":"read"}]}]}`
const launchUsage = `{"toolSearch":{"enabled":false},"mcpTools":[{"name":"mcp__service__read","serverName":"service","tokens":100}],"categories":[{"id":"mcp_tools","tokens":100}],"agents":[],"memoryFiles":[],"mcpInstructions":[]}`

type claudeLaunchFixture struct {
	agent                         *steeringClaude
	installed, mark, log, capture string
	options                       agent.LaunchOptions
}

func newClaudeLaunchFixture(t *testing.T, binary, helper, mode string, controls []string) claudeLaunchFixture {
	t.Helper()
	base := t.TempDir()
	if err := os.Chmod(base, 0700); err != nil {
		t.Fatal(err)
	}
	workspace, err := throwaway.Create(base)
	if err != nil {
		t.Fatal(err)
	}
	start, err := throwaway.ProcessStart(os.Getpid())
	if err != nil {
		t.Fatal(err)
	}
	if err = workspace.Publish(throwaway.Process{PID: os.Getpid(), StartTime: start}); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	})
	contents := filepath.Join(base, "Claude.app", "Contents")
	for _, part := range []string{"MacOS", "Resources", "capture"} {
		if err = os.MkdirAll(filepath.Join(contents, part), 0700); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(contents, "MacOS", "claude")
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	writeClaudeLaunchFile(t, installed, data, 0700)
	writeClaudeLaunchFile(t, filepath.Join(contents, "Info.plist"), []byte("synthetic bundle"), 0600)
	capture := filepath.Join(contents, "capture")
	var lines strings.Builder
	for i, body := range controls {
		subtype := []string{"initialize", "mcp_status", "get_context_usage"}[i]
		fmt.Fprintf(&lines, `{"request":%q,"response":{"type":"control_response","response":{"subtype":"success","request_id":"capture","response":%s}}}`+"\n", subtype, body)
	}
	writeClaudeLaunchFile(t, filepath.Join(capture, "control.jsonl"), []byte(lines.String()), 0600)
	writeClaudeLaunchFile(t, filepath.Join(capture, "stream.jsonl"), nil, 0600)
	writeClaudeLaunchFile(t, filepath.Join(capture, "meta.json"), []byte(`{"stream_end":"exit","exit_code":0,"stderr":""}`), 0600)
	log, mark := filepath.Join(base, "control.log"), filepath.Join(base, "pid")
	config, err := json.Marshal(map[string]any{"capture": capture, "control_log": log, "version": "synthetic"})
	if err != nil {
		t.Fatal(err)
	}
	writeClaudeLaunchFile(t, filepath.Join(contents, "Resources", "fake-claude.json"), config, 0600)
	copy, _, err := workspace.StageClaude(installed)
	if err != nil {
		t.Fatal(err)
	}
	a := newSteeringClaude(store.ClaudeCodeCopy{Path: copy.Path, Digest: hex.EncodeToString(copy.Sum[:])}, "synthetic-model", helper, []string{mark, mode}, "synthetic-claude-credential", workspace, nil)
	t.Cleanup(func() {
		if err := a.Stop(); err != nil {
			t.Error(err)
		}
	})
	hello := make(chan struct{})
	close(hello)
	return claudeLaunchFixture{a, installed, mark, log, capture, agent.LaunchOptions{Launch: 1, Prompt: "synthetic", Hello: hello, Served: []string{"read"}}}
}

func writeClaudeLaunchFile(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

func (f claudeLaunchFixture) launch(t *testing.T) (agent.SessionReport, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	return f.agent.Launch(ctx, f.options)
}

func (f claudeLaunchFixture) failure(t *testing.T, row string, step int) {
	t.Helper()
	_, err := f.launch(t)
	var failure *agent.LaunchFailure
	if !errors.As(err, &failure) || failure.Row != row || failure.Step != step {
		t.Fatalf("want %s step %d, got %v", row, step, err)
	}
	f.cleaned(t)
}

func (f claudeLaunchFixture) cleaned(t *testing.T) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(f.agent.workspace.Path(), fmt.Sprintf("claude-trial-%d", f.options.Launch))); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("trial directory remains: %v", err)
	}
	pid := f.agent.processPID
	if pid == 0 {
		return
	}
	ended, err := throwaway.GroupEnded(pid)
	if err != nil || !ended {
		t.Fatalf("group remains: ended=%t err=%v", ended, err)
	}
}

func TestSteeringClaudeLaunch(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	suitebuild.Build(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	suitebuild.Build(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	controls := []string{launchInitialize, launchStatus, launchUsage}
	t.Run("CopiedExecutable", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		report, err := f.launch(t)
		if err != nil {
			t.Fatal(err)
		}
		if strings.Join(report.Models, ",") != "synthetic-model" || string(report.Sampling) != "null" || len(report.Servers) != 1 || report.Servers[0].Status != "connected" {
			t.Fatal("session report missing observations")
		}
		raw, readErr := os.ReadFile(f.log)
		if readErr != nil {
			t.Fatal(readErr)
		}
		ids := map[string]bool{}
		for _, line := range strings.Split(strings.TrimSpace(string(raw)), "\n") {
			var request struct {
				ID string `json:"request_id"`
			}
			if json.Unmarshal([]byte(line), &request) != nil || !regexp.MustCompile(`^pql-[0-9a-f]{32}$`).MatchString(request.ID) || ids[request.ID] {
				t.Fatal("invalid or reused control id")
			}
			ids[request.ID] = true
		}
		if len(ids) != 3 {
			t.Fatal("control exchange did not run once in order")
		}
		if err = f.agent.Stop(); err != nil {
			t.Fatal(err)
		}
		f.cleaned(t)
		if err = os.Remove(f.installed); err != nil {
			t.Fatal(err)
		}
		f.options.Launch++
		if _, err = f.launch(t); err != nil {
			t.Fatal("copy did not survive installed removal", err)
		}
		if err = f.agent.Stop(); err != nil {
			t.Fatal(err)
		}
		f.cleaned(t)
		before, err := os.ReadFile(f.log)
		if err != nil {
			t.Fatal(err)
		}
		file, err := os.OpenFile(f.agent.copy.Path, os.O_APPEND|os.O_WRONLY, 0)
		if err != nil {
			t.Fatal(err)
		}
		_, writeErr := file.Write([]byte("\n"))
		if err = errors.Join(writeErr, file.Close()); err != nil {
			t.Fatal(err)
		}
		f.options.Launch++
		f.failure(t, "launch_agent", 5)
		after, err := os.ReadFile(f.log)
		if err != nil || string(after) != string(before) {
			t.Fatal("changed copy started")
		}
	})
	t.Run("RenamedReport", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{strings.Replace(launchInitialize, "output_style", "renamed_style", 1), launchStatus, launchUsage})
		f.failure(t, "launch_isolation", 8)
		raw, err := os.ReadFile(f.log)
		if err != nil || strings.Count(string(raw), "request_id") != 3 || strings.Contains(string(raw), "user") {
			t.Fatal("control exchange incomplete or prompt written")
		}
	})
	t.Run("BeforeHello", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "exit", controls)
		f.options.Hello = make(chan struct{})
		f.failure(t, "launch_agent", 5)
	})
	t.Run("DuringControl", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls[:1])
		f.failure(t, "launch_agent", 5)
	})
	t.Run("BeforeSuccess", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		original := f.agent.scan
		f.agent.scan = func(s string) bool {
			if strings.Contains(s, `"toolSearch"`) {
				f.agent.mu.Lock()
				p := f.agent.process
				f.agent.mu.Unlock()
				if p != nil {
					if err := syscall.Kill(p.PID, syscall.SIGKILL); err != nil {
						t.Error(err)
					}
					until := time.Now().Add(time.Second)
					for time.Now().Before(until) {
						exited, err := throwaway.ProcessExited(p.PID)
						if err != nil || exited {
							break
						}
						time.Sleep(time.Millisecond)
					}
				}
			}
			return original(s)
		}
		f.failure(t, "launch_agent", 5)
	})
	t.Run("FailedService", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, strings.Replace(launchStatus, "connected", "failed", 1), launchUsage})
		f.failure(t, "launch_isolation", 8)
		raw, err := os.ReadFile(f.log)
		if err != nil || strings.Count(string(raw), "mcp_status") != 1 || strings.Contains(string(raw), "get_context_usage") {
			t.Fatal("failed service kept polling")
		}
	})
	t.Run("RecordFault", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		path := filepath.Join(f.agent.workspace.Path(), "process.json")
		if err := os.Remove(path); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(path, 0700); err != nil {
			t.Fatal(err)
		}
		_, err := f.launch(t)
		var launch *agent.LaunchFailure
		if !isSteeringEngineFault(err) || errors.As(err, &launch) {
			t.Fatalf("record failure was not engine fault: %v", err)
		}
		f.cleaned(t)
		if raw, e := os.ReadFile(f.log); !errors.Is(e, os.ErrNotExist) || len(raw) != 0 {
			t.Fatal("input written before process record")
		}
	})
	t.Run("InstructionAncestor", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		writeClaudeLaunchFile(t, filepath.Join(f.agent.workspace.Path(), "CLAUDE.md"), []byte("synthetic instruction"), 0600)
		f.failure(t, "launch_agent", 5)
		if _, err := os.Stat(f.mark); !errors.Is(err, os.ErrNotExist) {
			t.Fatal("instruction ancestor started process")
		}
	})
	t.Run("HelloDeadline", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		f.options.Hello = make(chan struct{})
		f.failure(t, "launch_helper", 6)
	})
	t.Run("CredentialReply", func(t *testing.T) {
		initialize := strings.TrimSuffix(launchInitialize, "}") + `,"extra":"synthetic-claude-credential"}`
		f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{initialize, launchStatus, launchUsage})
		f.failure(t, "launch_isolation", 8)
	})
	t.Run("CredentialStderr", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"exit","exit_code":0,"stderr":"synthetic-claude-credential"}`), 0600)
		f.failure(t, "launch_isolation", 8)
	})
	t.Run("Credential", func(t *testing.T) {
		f := newClaudeLaunchFixture(t, binary, helper, "serve", controls)
		if f.agent.overlap != 162 {
			t.Fatalf("scan overlap=%d, want 162", f.agent.overlap)
		}
		for _, value := range []string{"synthetic-claude-credential", "c3ludGhldGljLWNsYXVkZS1jcmVkZW50aWFs", "73796e7468657469632d636c617564652d63726564656e7469616c"} {
			if !f.agent.ContainsClaudeCredential(value) {
				t.Fatal("credential form missed")
			}
		}
		if f.agent.ContainsClaudeCredential("ordinary text") {
			t.Fatal("ordinary text matched")
		}
		if _, err := f.agent.Send(context.Background(), "prompt"); err == nil || !strings.Contains(err.Error(), "not built yet") {
			t.Fatal("Send placeholder missing")
		}
	})
}
