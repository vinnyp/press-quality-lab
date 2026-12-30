package main

import (
	"bytes"
	"context"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/steering"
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

func newClaudeLaunchFixture(t *testing.T, binary, helper, mode string, controls []string, timeouts ...time.Duration) claudeLaunchFixture {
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
	// A plain file, not an application bundle: on macOS every copy of a
	// bundle that runs stalls every other process start for a while.
	for _, part := range []string{"bin", "resources", "capture"} {
		if err = os.MkdirAll(filepath.Join(base, part), 0700); err != nil {
			t.Fatal(err)
		}
	}
	installed := filepath.Join(base, "bin", "claude")
	data, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	writeClaudeLaunchFile(t, installed, data, 0700)
	// The fake finds its configuration from this marker line, which the
	// single-file copy carries along.
	data, err = os.ReadFile(installed)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\nPQL-FAKE-RESOURCES:"+filepath.Join(base, "resources")+"\n")...)
	if err = testexecfile.WriteFile(installed, data, 0700); err != nil {
		t.Fatal(err)
	}
	capture := filepath.Join(base, "capture")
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
	writeClaudeLaunchFile(t, filepath.Join(base, "resources", "fake-claude.json"), config, 0600)
	copy, _, err := workspace.StageClaude(installed)
	if err != nil {
		t.Fatal(err)
	}
	timeout := steeringTrialTimeout(commandOptions{})
	if len(timeouts) > 0 {
		timeout = timeouts[0]
	}
	a := newSteeringClaude(store.ClaudeCodeCopy{Path: copy.Path, Digest: hex.EncodeToString(copy.Sum[:])}, "synthetic-model", helper, []string{mark, mode}, "synthetic-claude-credential", "SYNTHETIC_DECLARED_CLAUDE", workspace, timeout)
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
	if err := testexecfile.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}

// claudeLaunchTestBound bounds one fake Claude Code launch. No row relies on
// reaching it: every row ends on its own outcome first, and HelloDeadline, which
// waits for a bound by design, uses its own short claudeHelloDeadlineBound. Under
// a full gate run beside other macOS work (load average about 45) a 2 s bound was reached by rows that pass
// alone (launch_isolation: control reply bound reached), so 10 s leaves margin while a
// hung launch still fails quickly.
const claudeLaunchTestBound = 10 * time.Second

// claudeHelloDeadlineBound is the bound of the HelloDeadline row, which never
// closes Hello and expects the bound to be reached. Load cannot change its
// outcome, so it is short.
const claudeHelloDeadlineBound = time.Second

func (f claudeLaunchFixture) launch(t *testing.T) (agent.SessionReport, error) {
	t.Helper()
	return f.launchWithin(t, claudeLaunchTestBound)
}

func (f claudeLaunchFixture) launchWithin(t *testing.T, bound time.Duration) (agent.SessionReport, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), bound)
	defer cancel()
	return f.agent.Launch(ctx, f.options)
}

func (f claudeLaunchFixture) failure(t *testing.T, row string, step int) {
	t.Helper()
	f.failureWithin(t, row, step, claudeLaunchTestBound)
}

func (f claudeLaunchFixture) failureWithin(t *testing.T, row string, step int, bound time.Duration) {
	t.Helper()
	_, err := f.launchWithin(t, bound)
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
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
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
		data, err := os.ReadFile(f.agent.copy.Path)
		if err != nil {
			t.Fatal(err)
		}
		data = append(data, []byte("\n")...)
		if err = testexecfile.WriteFile(f.agent.copy.Path, data, 0700); err != nil {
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
		// The fake opens its control log before it reads input, so an empty log is
		// a fake that started and was stopped; only a written line is input.
		raw, e := os.ReadFile(f.log)
		if e != nil && !errors.Is(e, os.ErrNotExist) {
			t.Fatal(e)
		}
		if len(raw) != 0 {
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
		f.failureWithin(t, "launch_helper", 6, claudeHelloDeadlineBound)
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
		for _, value := range []string{
			"synthetic-claude-credential",
			// QL23 full encoded forms.
			"c3ludGhldGljLWNsYXVkZS1jcmVkZW50aWFs",
			hex.EncodeToString([]byte("synthetic-claude-credential")),
		} {
			if !f.agent.ContainsClaudeCredential(value) {
				t.Fatal("credential form missed")
			}
		}
		if f.agent.ContainsClaudeCredential("ordinary text") {
			t.Fatal("ordinary text matched")
		}
		if _, err := f.agent.Send(context.Background(), "prompt"); err == nil || !strings.Contains(err.Error(), "not running") {
			t.Fatal("Send accepted without launch")
		}
	})
}

const claudeResultLine = `{"type":"result","subtype":"success","is_error":false,"total_cost_usd":0.125}` + "\n"

func TestSteeringClaudeSend(t *testing.T) {
	dir := t.TempDir()
	binary, helper, streamBinary := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper"), filepath.Join(dir, "stream")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", streamBinary)
	for _, row := range []struct {
		name, mode, stream, end string
		custom                  bool
	}{
		{"BufferedResult", "exit", claudeResultLine, "result", false},
		{"ResultStopsWithoutExit", "never", claudeResultLine, "result", false},
		{"NoResult", "exit", "", "no_result", false},
		{"Timeout", "never", "", "timeout", false},
		{"PromptEOF", "exit", claudeResultLine, "result", true},
		{"RawStderr", "exit", claudeResultLine, "result", true},
		{"SplitLine", "split", claudeResultLine, "result", true},
		{"IgnoreTERM", "ignore", claudeResultLine, "result", true},
		{"HeldPipe", "held", "", "no_result", true},
		{"ImmediateRow", "never", `{"type":"rate_limit_event","rate_limit_info":{"status":"rejected"}}` + "\n", "harness_stop", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			executable := binary
			if row.custom {
				executable = streamBinary
			}
			timeout := time.Second
			if row.name == "Timeout" && scriptedSteeringFlags() {
				timeout = steeringTrialTimeout(commandOptions{Mode: "live", Seams: []string{"trial-timeout=1"}})
				if timeout != time.Second {
					t.Fatal("trial timeout seam differs from one second")
				}
			}
			f := newClaudeLaunchFixture(t, executable, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, timeout)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(row.stream), 0600)
			stderr := ""
			if row.name == "RawStderr" {
				stderr = strings.Repeat("z", 100000)
			}
			meta, err := json.Marshal(map[string]any{"stream_end": row.mode, "exit_code": 0, "stderr": stderr})
			if err != nil {
				t.Fatal(err)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
			var ends atomic.Int32
			var observedMu sync.Mutex
			var observed []byte
			var channels []string
			f.agent.streamObserve = func(channel string, raw []byte) {
				observedMu.Lock()
				defer observedMu.Unlock()
				channels = append(channels, channel)
				if channel == "stdin" && string(raw) != "frame\n\nsynthetic <request>" {
					t.Error("prompt arrival lost text")
				}
			}
			f.options.Observe = func(raw []byte) { observedMu.Lock(); defer observedMu.Unlock(); observed = append(observed, raw...) }
			f.options.End = func(end string, cost *string) {
				ends.Add(1)
				if end != row.end {
					t.Errorf("end=%s want=%s", end, row.end)
				}
				if end == "result" && (cost == nil || *cost != "0.125") {
					t.Errorf("result cost=%v", cost)
				}
				f.agent.mu.Lock()
				p := f.agent.process
				f.agent.mu.Unlock()
				if row.name == "ResultStopsWithoutExit" || row.name == "IgnoreTERM" {
					time.Sleep(30 * time.Millisecond)
					exited, e := throwaway.ProcessExited(p.PID)
					if e != nil || exited {
						t.Errorf("End after process stopped: exited=%v error=%v", exited, e)
					}
				}
				observedMu.Lock()
				defer observedMu.Unlock()
				if row.stream != "" && !strings.Contains(string(observed), row.stream) {
					t.Error("End before Observe")
				}
			}
			if _, err = f.launch(t); err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			if row.name == "HeldPipe" {
				defer func() { time.Sleep(max(0, time.Until(start.Add(2300*time.Millisecond)))) }()
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			out, err := f.agent.Send(ctx, "frame\n\nsynthetic <request>")
			elapsed := time.Since(start)
			if err != nil || out.End != row.end || ends.Load() != 1 {
				t.Fatalf("end=%s callbacks=%d error=%v", out.End, ends.Load(), err)
			}
			if out.Text != "frame\n\nsynthetic <request>" || string(out.Sampling) != "null" {
				t.Error("prompt text or sampling missing")
			}
			if row.end == "result" && (out.Cost == nil || *out.Cost != "0.125") {
				t.Fatal("cost lost")
			}
			if row.name == "Timeout" && (elapsed < 900*time.Millisecond || elapsed > 1800*time.Millisecond) {
				t.Fatalf("timeout took %s", elapsed)
			}
			if row.name == "IgnoreTERM" && (elapsed < 1900*time.Millisecond || elapsed > 3*time.Second) {
				t.Fatalf("TERM bound took %s", elapsed)
			}
			if row.name == "HeldPipe" && elapsed > 500*time.Millisecond {
				t.Fatalf("held pipe took %s", elapsed)
			}
			f.cleaned(t)
			observedMu.Lock()
			promptAt := slices.Index(channels, "stdin")
			if promptAt < 3 || slices.Contains(channels[promptAt+1:], "stdin") {
				t.Errorf("prompt arrival missing, repeated, or before controls: %v", channels)
			}
			if row.stream != "" && (promptAt < 0 || !slices.Contains(channels[promptAt+1:], "stdout")) {
				t.Errorf("stream output did not follow prompt: %v", channels)
			}
			if row.name == "RawStderr" && strings.Count(string(observed), "z") != 100000 {
				t.Error("stderr chunk lost or observed repeatedly")
			}
			if strings.Count(string(observed), `"type":"result"`) != strings.Count(row.stream, `"type":"result"`) {
				t.Error("raw line observed repeatedly")
			}
			observedMu.Unlock()
			if row.custom {
				raw, e := os.ReadFile(f.log + ".prompt")
				var prompt struct {
					Type    string                         `json:"type"`
					Message struct{ Role, Content string } `json:"message"`
				}
				if e != nil || json.Unmarshal(raw, &prompt) != nil || prompt.Type != "user" || prompt.Message.Role != "user" || prompt.Message.Content != "frame\n\nsynthetic <request>" || strings.Count(string(raw), "\n") != 1 {
					t.Fatal("prompt framing differs or EOF not received")
				}
			}
		})
	}
}

func TestSteeringClaudeSendConcurrentStop(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, cancelled := range []bool{false, true} {
		name := "Stop"
		if cancelled {
			name = "Cancel"
		}
		t.Run(name, func(t *testing.T) {
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"never","exit_code":0,"stderr":""}`), 0600)
			ready := make(chan struct{})
			f.options.Observe = func(raw []byte) {
				if strings.Contains(string(raw), `"ready"`) {
					close(ready)
				}
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte("{\"type\":\"ready\"}\n"), 0600)
			if _, err := f.launch(t); err != nil {
				t.Fatal(err)
			}
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			done := make(chan error, 1)
			go func() { _, err := f.agent.Send(ctx, "synthetic"); done <- err }()
			select {
			case <-ready:
			case <-time.After(3 * time.Second):
				t.Fatal("prompt did not reach process")
			}
			start := time.Now()
			if cancelled {
				cancel()
			} else {
				var wg sync.WaitGroup
				for range 100 {
					wg.Go(func() {
						if err := f.agent.Stop(); err != nil {
							t.Error(err)
						}
					})
				}
				wg.Wait()
			}
			select {
			case err := <-done:
				if cancelled && !errors.Is(err, context.Canceled) || !cancelled && err != nil {
					t.Fatalf("Send error=%v", err)
				}
			case <-time.After(3 * time.Second):
				t.Fatal("Send remained blocked")
			}
			if time.Since(start) > 2500*time.Millisecond {
				t.Fatal("Stop exceeded owner bound")
			}
			f.cleaned(t)
		})
	}
}

func TestSteeringClaudePromptFailure(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	if err := f.agent.process.CloseInput(); err != nil {
		t.Fatal(err)
	}
	_, err := f.agent.Send(context.Background(), "synthetic")
	var write *agent.PromptWriteError
	if !errors.As(err, &write) {
		t.Fatalf("prompt error=%v", err)
	}
	f.cleaned(t)
}

func TestSteeringClaudeTimeoutBufferedResult(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	f.agent.timeout = time.Second
	scan := f.agent.scan
	f.agent.scan = func(s string) bool {
		if strings.Contains(s, `"type":"result"`) {
			time.Sleep(1100 * time.Millisecond)
		}
		return scan(s)
	}
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(claudeResultLine), 0600)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"never","exit_code":0,"stderr":""}`), 0600)
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	out, err := f.agent.Send(context.Background(), "synthetic")
	if err != nil || out.End != "result" || out.Cost == nil || *out.Cost != "0.125" {
		t.Fatalf("buffered result lost: %+v error=%v", out, err)
	}
	f.cleaned(t)
}

type trialClaude struct {
	*steeringClaude
	capture string
}

func (a trialClaude) Launch(ctx context.Context, o agent.LaunchOptions) (agent.SessionReport, error) {
	var tools, mcpTools []map[string]any
	for _, name := range o.Served {
		tools = append(tools, map[string]any{"name": name})
		mcpTools = append(mcpTools, map[string]any{"name": "mcp__service__" + name, "serverName": "service", "tokens": 100})
	}
	instructions := []any{}
	if o.Instructions != nil {
		instructions = append(instructions, map[string]any{"serverName": "service"})
	}
	status := map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": "connected", "tools": tools}}}
	usage := map[string]any{"toolSearch": map[string]any{"enabled": false}, "mcpTools": mcpTools, "categories": []any{map[string]any{"id": "mcp_tools", "tokens": 100 * len(tools)}}, "agents": []any{}, "memoryFiles": []any{}, "mcpInstructions": instructions}
	var replies strings.Builder
	for i, body := range []any{json.RawMessage(launchInitialize), status, usage} {
		raw, e := json.Marshal(map[string]any{"request": []string{"initialize", "mcp_status", "get_context_usage"}[i], "response": map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "response": body}}})
		if e != nil {
			return agent.SessionReport{}, e
		}
		replies.Write(raw)
		replies.WriteByte('\n')
	}
	if e := os.WriteFile(filepath.Join(a.capture, "control.jsonl"), []byte(replies.String()), 0600); e != nil {
		return agent.SessionReport{}, e
	}
	a.arguments = []string{"__pql_gateway", "--socket", o.Socket, "--token", o.Token, "--build", o.BuildID, "--frame-bytes", "2097152"}
	return a.steeringClaude.Launch(ctx, o)
}

func TestSteeringClaudeArrivalDrain(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "stream")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	for _, mode := range []string{"call", "call_split"} {
		for _, stopping := range []bool{false, true} {
			name := mode + "_forward"
			if stopping {
				name = mode + "_stop"
			}
			t.Run(name, func(t *testing.T) {
				o := loggedTrialOptions(t)
				subjectLog := withheldSubjectLog(t, &o)
				controls := []string{launchInitialize, strings.ReplaceAll(launchStatus, "read", "echo_result"), strings.ReplaceAll(launchUsage, "read", "echo_result")}
				f := newClaudeLaunchFixture(t, binary, binary, "serve", controls)
				// The fixture writes the second half of a split line 25 ms after
				// the call. Give the drain a bound far above that, so a late timer
				// on a loaded runner cannot make the call outrun the stop line.
				f.agent.partialEnding = 2 * time.Second
				stream := `{"type":"assistant","message":{"id":"m","model":"synthetic-model","content":[{"type":"tool_use","id":"c","name":"mcp__service__echo_result","input":{}}]}}` + "\n"
				if stopping {
					stream = strings.ReplaceAll(stream, `"synthetic-model"`, `"<synthetic>"`)
				}
				writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
				meta, err := json.Marshal(map[string]any{"stream_end": mode})
				if err != nil {
					t.Fatal(err)
				}
				writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
				ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				defer cancel()
				trial, err := runSteeringTrial(ctx, trialClaude{f.agent, f.capture}, o)
				if err != nil {
					t.Fatal(err)
				}
				want := 1
				if stopping {
					want = 0
					if trial.Snapshot.End != "harness_stop" {
						t.Fatalf("end=%s", trial.Snapshot.End)
					}
				}
				assertWithheldSubjectCalls(t, subjectLog, want)
				if len(trial.Journal) != want {
					t.Fatalf("journal has %d entries, want %d", len(trial.Journal), want)
				}
				f.cleaned(t)
			})
		}
	}
}

func TestSteeringClaudeOversizedObservation(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	stream := `{"type":"system","padding":"` + strings.Repeat("x", 67108864) + `"}` + "\n"
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
	var observed atomic.Int64
	f.options.Observe = func(raw []byte) {
		if bytes.HasPrefix(raw, []byte(`{"type":"system"`)) {
			observed.Add(int64(len(raw)))
		}
	}
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	// The 64 MiB line took more than 5 s on CI under -race (context deadline
	// exceeded after 6.2 s), so under -race the timeout is 60 s. Without -race
	// it stays 5 s.
	timeout := 5 * time.Second
	if raceEnabled {
		timeout = 60 * time.Second
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	out, err := f.agent.Send(ctx, "synthetic")
	if err != nil || out.End != "harness_stop" || observed.Load() != 67108865 || !slices.Contains(out.Evidence, "transcript_truncated") {
		t.Fatalf("oversized line: end=%s bytes=%d evidence=%v error=%v", out.End, observed.Load(), out.Evidence, err)
	}
	f.cleaned(t)
}

func TestSteeringClaudeLateCredential(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "stream")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	f := newClaudeLaunchFixture(t, binary, binary, "serve", []string{launchInitialize, launchStatus, launchUsage})
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(claudeResultLine), 0600)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"term"}`), 0600)
	var found atomic.Int32
	scan := f.agent.scan
	f.agent.scan = func(s string) bool {
		seen := scan(s)
		if seen {
			found.Add(1)
		}
		return seen
	}
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := f.agent.Send(ctx, "synthetic")
	if err != nil || out.End != "result" || found.Load() < 2 {
		t.Fatalf("late scans=%d end=%s error=%v", found.Load(), out.End, err)
	}
	f.cleaned(t)
}

func TestSteeringClaudeEndDuringStop(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "fake-claude"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(claudeResultLine), 0600)
	ready, release := make(chan struct{}), make(chan struct{})
	var releaseOnce sync.Once
	defer releaseOnce.Do(func() { close(release) })
	scan := f.agent.scan
	f.agent.scan = func(s string) bool {
		if strings.Contains(s, `"type":"result"`) {
			close(ready)
			<-release
		}
		return scan(s)
	}
	var ends atomic.Int32
	f.options.End = func(end string, _ *string) {
		if end != "result" {
			t.Errorf("end=%s", end)
		}
		ends.Add(1)
	}
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	sendDone, stopDone := make(chan error, 1), make(chan error, 1)
	go func() { _, err := f.agent.Send(ctx, "synthetic"); sendDone <- err }()
	select {
	case <-ready:
	case <-ctx.Done():
		t.Fatal("no result read")
	}
	go func() { stopDone <- f.agent.Stop() }()
	// Keep the line on the reader until the process owner has received Stop.
	until := time.Now().Add(time.Second)
	for {
		exited, err := throwaway.ProcessExited(f.agent.processPID)
		if errors.Is(err, os.ErrNotExist) || err == nil && exited {
			break
		}
		if err != nil || time.Now().After(until) {
			t.Fatal("Stop did not reach owner")
		}
		time.Sleep(time.Millisecond)
	}
	releaseOnce.Do(func() { close(release) })
	if err := <-stopDone; err != nil {
		t.Fatal(err)
	}
	if err := <-sendDone; err != nil {
		t.Fatal(err)
	}
	if ends.Load() != 1 {
		t.Fatalf("end callbacks=%d", ends.Load())
	}
	f.cleaned(t)
}

func TestSteeringClaudeTimeoutTermOutput(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, row := range []struct{ name, stream string }{
		{"Result", claudeResultLine},
		{"Synthetic", `{"type":"assistant","message":{"id":"m","model":"<synthetic>","content":[]}}` + "\n"},
		{"NonJSON", "invalid\n"},
		{"Partial", `{"type":`},
	} {
		t.Run(row.name, func(t *testing.T) {
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, 100*time.Millisecond)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(row.stream), 0600)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"term_output"}`), 0600)
			var observed []byte
			f.options.Observe = func(raw []byte) { observed = append(observed, raw...) }
			if _, err := f.launch(t); err != nil {
				t.Fatal(err)
			}
			observed = nil
			out, err := f.agent.Send(context.Background(), "synthetic request")
			if err != nil || out.End != "timeout" || len(out.Evidence) != 0 || out.Cost != nil || len(out.Models) != 0 {
				t.Fatalf("timeout observations=%+v error=%v", out, err)
			}
			if !bytes.Contains(observed, []byte(row.stream)) {
				t.Fatal("TERM output was not exercised")
			}
			f.cleaned(t)
		})
	}
}

func TestSteeringClaudeInterruptObservations(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	for _, fixed := range []bool{false, true} {
		name := "DuringTrial"
		if fixed {
			name = "AfterResult"
		}
		t.Run(name, func(t *testing.T) {
			f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, 10*time.Second)
			stream := `{"type":"assistant","message":{"id":"m","model":"synthetic-model","content":[{"type":"tool_use","id":"c","name":"mcp__service__read","input":{"key":"value"}}]}}` + "\n"
			if fixed {
				stream += claudeResultLine
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"ignore"}`), 0600)
			ctx, cancel := context.WithCancel(context.Background())
			defer cancel()
			f.options.End = func(end string, _ *string) {
				if fixed && end == "result" {
					cancel()
				}
			}
			if !fixed {
				// This callback runs before parsing; Send must wait for the reader to finish.
				f.options.Observe = func(raw []byte) {
					if bytes.Contains(raw, []byte(`"type":"assistant"`)) {
						cancel()
					}
				}
			}
			if _, err := f.launch(t); err != nil {
				t.Fatal(err)
			}
			out, err := f.agent.Send(ctx, "synthetic request")
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("interrupt error=%v", err)
			}
			if out.Text != "synthetic request" || string(out.Sampling) != "null" || len(out.Models) != 1 || out.Models[0] != "synthetic-model" || len(out.Calls) != 1 {
				t.Fatalf("unfinished observations=%+v", out)
			}
			if out.Calls[0].Name != "read" || string(out.Calls[0].Arguments) != `{"key":"value"}` {
				t.Fatalf("calls=%+v", out.Calls)
			}
			if fixed && (out.End != "result" || out.Cost == nil || *out.Cost != "0.125" || len(out.Evidence) != 0) {
				t.Fatalf("fixed result lost=%+v", out)
			}
			if !fixed && len(out.Evidence) != 0 {
				t.Fatalf("interrupt added rows=%v", out.Evidence)
			}
			if !fixed && f.agent.end != "" {
				t.Fatalf("Send fixed interrupt end=%s", f.agent.end)
			}
			f.cleaned(t)
		})
	}
}

func TestSteeringClaudeStandaloneStopBound(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"ignore"}`), 0600)
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- f.agent.Stop() }()
	<-f.agent.cleanup.request
	// Model cleanup work after the TERM grace, within the KILL confirmation allowance.
	f.agent.mu.Lock()
	time.Sleep(3 * time.Second)
	f.agent.mu.Unlock()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	f.cleaned(t)
}

func TestSteeringClaudePartialWithoutEnd(t *testing.T) {
	dir := t.TempDir()
	binary, helper := filepath.Join(dir, "stream"), filepath.Join(dir, "helper")
	CachedPackageBuild(t, "internal/corpusrunner/testdata/fake-claude", "", binary)
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage})
	stream := "{}\n" + strings.Repeat("x", 67108865)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(stream), 0600)
	// Freeze only the parser to exercise a partial read that cannot establish a new end.
	f.options.Observe = func(raw []byte) {
		if string(raw) == "{}\n" {
			f.agent.parser.FixEnd("result")
		}
	}
	f.options.End = func(end string, _ *string) {
		if end == "" {
			t.Error("empty end notification")
		}
	}
	f.agent.streamStop = func(row string) {
		if row == "" {
			t.Error("empty stop notification")
		}
	}
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	out, err := f.agent.Send(context.Background(), "synthetic")
	if err != nil || out.End != "result" {
		t.Fatalf("end=%s error=%v", out.End, err)
	}
	f.cleaned(t)
}

func TestSteeringClaudeInterruptRows(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "stream")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	f := newClaudeLaunchFixture(t, binary, binary, "serve", nil)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(`{"type":"assistant","message":{"id":"m","model":"synthetic-model","content":[]}}`+"\n"), 0600)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"trial":true,"stream_end":"ignore"}`), 0600)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	scan := f.agent.scan
	f.agent.scan = func(raw string) bool {
		if strings.Contains(raw, `"type":"assistant"`) {
			cancel()
		}
		return scan(raw)
	}
	trial, err := runSteeringTrial(ctx, trialClaude{f.agent, f.capture}, loggedTrialOptions(t))
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("interrupt error=%v", err)
	}
	assertLoggedTrial(t, trial, "interrupt", []steering.RowEvidence{{Row: "operator_interrupt"}}, nil)
	if len(trial.Observations.Models) != 1 {
		t.Fatal("trial did not observe the assistant event")
	}
	for _, row := range trial.Snapshot.Evidence {
		if row.AfterEnd && row.Row == "transcript_truncated" {
			t.Fatalf("interrupt added after-end row: %+v", row)
		}
	}
	f.cleaned(t)
}

func TestSteeringClaudeOmittedCredentialAfterFixedEnd(t *testing.T) {
	binary := filepath.Join(t.TempDir(), "stream")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	helper := filepath.Join(t.TempDir(), "helper")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-launch-helper", "", helper)
	f := newClaudeLaunchFixture(t, binary, helper, "serve", []string{launchInitialize, launchStatus, launchUsage}, 60*time.Second)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), []byte(`{"stream_end":"exit"}`), 0600)
	writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte("{}\n"+strings.Repeat("x", (64<<20)+2)+"synthetic-claude-credential\n"), 0600)
	log := steering.NewTrialLog()
	if err := log.PromptSent(); err != nil {
		t.Fatal(err)
	}
	f.agent.fixedEnd = func() string { return log.Snapshot().End }
	// Fix the end without requesting shutdown; the reader can finish the
	// overlong line before the synthetic process exits on its own.
	f.options.Observe = func(raw []byte) {
		if string(raw) == "{}\n" {
			if err := log.AgentEnd("result", nil); err != nil {
				t.Error(err)
			}
			f.agent.parser.FixEnd("result")
		}
	}
	f.agent.credentialFound = func() {
		if err := log.ReportEvidence("claude_credential_seen"); err != nil {
			t.Error(err)
		}
	}
	if _, err := f.launch(t); err != nil {
		t.Fatal(err)
	}
	out, err := f.agent.Send(context.Background(), "synthetic")
	if err != nil || out.End != "result" {
		t.Fatalf("end=%s error=%v", out.End, err)
	}
	snap := log.Snapshot()
	if snap.End != "result" || len(snap.Evidence) != 1 || snap.Evidence[0].Row != "claude_credential_seen" || !snap.Evidence[0].AfterEnd {
		t.Fatalf("late omitted evidence: %+v", snap)
	}
	f.cleaned(t)
}

// TestSteeringClaudeSplitFrameTeardown stops Claude Code between a gateway
// frame's header and its body. After the trial's end is fixed that is teardown
// (errata E-5, E-6).
func TestSteeringClaudeSplitFrameTeardown(t *testing.T) {
	dir := t.TempDir()
	binary := filepath.Join(dir, "stream")
	CachedPackageBuild(t, "cmd/pql/testdata/claude-stream", "", binary)
	assistant := `{"type":"assistant","message":{"id":"m","model":"<synthetic>","content":[{"type":"text","text":"x"}]}}` + "\n"
	for _, row := range []struct {
		name, mode, stream, end string
	}{
		{"HarnessStop", "split_frame", assistant, "harness_stop"},
		{"ResultThenSplitFrame", "split_frame", claudeResultLine, "result"},
		{"EndedByExitThenSplitFrame", "split_frame_exit", claudeResultLine, "result"},
	} {
		t.Run(row.name, func(t *testing.T) {
			o := loggedTrialOptions(t)
			subjectLog := withheldSubjectLog(t, &o)
			controls := []string{launchInitialize, strings.ReplaceAll(launchStatus, "read", "echo_result"), strings.ReplaceAll(launchUsage, "read", "echo_result")}
			f := newClaudeLaunchFixture(t, binary, binary, "serve", controls)
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "stream.jsonl"), []byte(row.stream), 0600)
			meta, err := json.Marshal(map[string]any{"stream_end": row.mode})
			if err != nil {
				t.Fatal(err)
			}
			writeClaudeLaunchFile(t, filepath.Join(f.capture, "meta.json"), meta, 0600)
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			trial, err := runSteeringTrial(ctx, trialClaude{f.agent, f.capture}, o)
			if err != nil {
				t.Fatal(err)
			}
			if trial.Snapshot.End != row.end {
				t.Fatalf("end=%s, want %s", trial.Snapshot.End, row.end)
			}
			assertWithheldSubjectCalls(t, subjectLog, 0)
			if len(trial.Journal) != 0 {
				t.Fatalf("journal has %d entries", len(trial.Journal))
			}
			f.cleaned(t)
		})
	}
}
