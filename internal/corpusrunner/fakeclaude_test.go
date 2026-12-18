package corpusrunner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

var fakeClaudeBuild struct {
	sync.Once
	claude, mcp []byte
}

func fakeClaudePrograms(t *testing.T) (string, string) {
	t.Helper()
	fakeClaudeBuild.Do(func() {
		dir := t.TempDir()
		claude, mcp := filepath.Join(dir, "claude"), filepath.Join(dir, "mcp")
		t.Setenv("GOPROXY", "off")
		t.Setenv("GOSUMDB", "off")
		t.Setenv("GOTOOLCHAIN", "local")
		suitebuild.Build(t, "internal/corpusrunner/testdata/fake-claude", "", claude)
		suitebuild.Build(t, "internal/corpusrunner/testdata/fake-mcp", "", mcp)
		var err error
		fakeClaudeBuild.claude, err = os.ReadFile(claude)
		if err != nil {
			t.Fatal(err)
		}
		fakeClaudeBuild.mcp, err = os.ReadFile(mcp)
		if err != nil {
			t.Fatal(err)
		}
	})
	dir := t.TempDir()
	claude, mcp := filepath.Join(dir, "claude"), filepath.Join(dir, "mcp")
	writeFakeFile(t, claude, fakeClaudeBuild.claude, 0700)
	writeFakeFile(t, mcp, fakeClaudeBuild.mcp, 0700)
	return claude, mcp
}

// installFakeClaude creates the reusable corpus bundle and PATH entry.
func installFakeClaude(t *testing.T, dir, capture string, edits []string, version, log string) string {
	t.Helper()
	binary, _ := fakeClaudePrograms(t)
	contents := filepath.Join(dir, "Claude.app", "Contents")
	for _, name := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(contents, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	copyFakeFile(t, binary, filepath.Join(contents, "MacOS", "claude"), 0700)
	writeFakeFile(t, filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0"?><plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string></dict></plist>`), 0600)
	data, err := json.Marshal(map[string]any{"capture": capture, "edits": edits, "version": version, "control_log": log})
	if err != nil {
		t.Fatal(err)
	}
	writeFakeFile(t, filepath.Join(contents, "Resources", "fake-claude.json"), data, 0600)
	bin := filepath.Join(dir, "bin")
	if err = os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(bin, "claude")
	if err = os.Symlink(filepath.Join("..", "Claude.app", "Contents", "MacOS", "claude"), link); err != nil {
		t.Fatal(err)
	}
	return link
}
func writeFakeFile(t *testing.T, path string, data []byte, mode os.FileMode) {
	t.Helper()
	if err := os.WriteFile(path, data, mode); err != nil {
		t.Fatal(err)
	}
}
func copyFakeFile(t *testing.T, from, to string, mode os.FileMode) {
	t.Helper()
	data, err := os.ReadFile(from)
	if err != nil {
		t.Fatal(err)
	}
	writeFakeFile(t, to, data, mode)
}
func fakeCapture(t *testing.T, name string) string {
	t.Helper()
	p, err := filepath.Abs(filepath.Join("../../docs/specs/steering-collection-1.0/captures", name))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// LS16 and LS17 literals are independent of the executable's tables.
func fakeLaunch(t *testing.T, dir string) ([]string, []string) {
	t.Helper()
	_, mcp := fakeClaudePrograms(t)
	config := filepath.Join(dir, "mcp.json")
	data, err := json.Marshal(map[string]any{"mcpServers": map[string]any{"service": map[string]any{"command": mcp, "args": []string{filepath.Join(dir, "calls.jsonl")}}}})
	if err != nil {
		t.Fatal(err)
	}
	writeFakeFile(t, config, data, 0600)
	args := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", config, "--tools", "", "--allowedTools", "mcp__service__*", "--setting-sources", "", "--max-turns", "12", "--max-budget-usd", "0.5", "--model", "synthetic-model"}
	environment := []string{"HOME=" + dir, "CLAUDE_CONFIG_DIR=" + dir, "PATH=/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_OAUTH_TOKEN=synthetic-claude-credential", "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB=1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS=1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY=1", "ENABLE_TOOL_SEARCH=false", "MCP_PROTOCOL_NEGOTIATION=legacy", "CLAUDE_CODE_MAX_RETRIES=2", "DISABLE_AUTOUPDATER=1", "DISABLE_TELEMETRY=1", "DISABLE_ERROR_REPORTING=1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC=1"}
	return args, environment
}
func fakeCommand(t *testing.T, bin string, args, environment []string) *exec.Cmd {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	t.Cleanup(cancel)
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = environment
	cmd.WaitDelay = 2 * time.Second
	return cmd
}
func TestFakeClaudeVersion(t *testing.T) {
	dir := t.TempDir()
	bin := installFakeClaude(t, dir, fakeCapture(t, "t01-task"), nil, "configured version", filepath.Join(dir, "control"))
	resolved, err := filepath.EvalSymlinks(bin)
	if err != nil {
		t.Fatal(err)
	}
	expectedBundle, err := filepath.EvalSymlinks(filepath.Join(dir, "Claude.app"))
	if err != nil {
		t.Fatal(err)
	}
	bundle, err := throwaway.ClaudeBundle(resolved)
	if err != nil || bundle != expectedBundle {
		t.Fatalf("bundle recognition: %q %v", bundle, err)
	}
	out, err := fakeCommand(t, bin, []string{"--version"}, []string{}).CombinedOutput()
	if err != nil || string(out) != "configured version\n" {
		t.Fatalf("version: %q %v", out, err)
	}
	for _, key := range []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"} {
		t.Run(key, func(t *testing.T) {
			out, err := fakeCommand(t, bin, []string{"--version"}, []string{key + "=synthetic"}).CombinedOutput()
			if err == nil || !strings.Contains(string(out), "version environment forbids "+key) {
				t.Fatalf("credential refusal: %q %v", out, err)
			}
		})
	}
}
func TestFakeClaudeEdits(t *testing.T) {
	for _, edits := range [][]string{nil, {"extra_server"}} {
		dir := t.TempDir()
		bin := installFakeClaude(t, dir, fakeCapture(t, "t01-task"), edits, "version", filepath.Join(dir, "control"))
		out, err := fakeCommand(t, bin, []string{"--version"}, []string{}).CombinedOutput()
		if len(edits) == 0 {
			if err != nil || string(out) != "version\n" {
				t.Fatalf("positive control: %q %v", out, err)
			}
		} else if err == nil || !strings.Contains(string(out), `unsupported edit "extra_server"`) {
			t.Fatalf("edit refusal: %q %v", out, err)
		}
	}
}

func TestFakeClaudeGuards(t *testing.T) {
	dir := t.TempDir()
	bin := installFakeClaude(t, dir, fakeCapture(t, "t06-no-call"), nil, "version", filepath.Join(dir, "control"))
	args, environment := fakeLaunch(t, dir)
	run := func(t *testing.T, a, e []string, want string) {
		t.Helper()
		cmd := fakeCommand(t, bin, a, e)
		cmd.Stdin = strings.NewReader("{\"type\":\"user\"}\n")
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		err := cmd.Run()
		if want == "" {
			if err != nil {
				t.Fatalf("positive control: %v %s", err, stderr.String())
			}
			return
		}
		if err == nil || !strings.Contains(stderr.String(), want) {
			t.Fatalf("guard: %v %s", err, stderr.String())
		}
	}
	run(t, args, environment, "")
	for _, name := range []string{"added_argument", "missing_argument", "reordered_argument", "added_variable", "missing_variable", "fixed_variable", "empty_variable"} {
		t.Run(name, func(t *testing.T) {
			a := append([]string{}, args...)
			e := append([]string{}, environment...)
			want := ""
			switch name {
			case "added_argument":
				a = append(a, "extra")
				want = "argument count"
			case "missing_argument":
				a = a[1:]
				want = "argument count"
			case "reordered_argument":
				a[1], a[2] = a[2], a[1]
				want = "argument 1"
			case "added_variable":
				e = append(e, "EXTRA=1")
				want = "unexpected or duplicate environment name EXTRA"
			case "missing_variable":
				e = e[1:]
				want = "missing environment name HOME"
			case "fixed_variable":
				e[7] = "ENABLE_TOOL_SEARCH=true"
				want = "environment value differs for ENABLE_TOOL_SEARCH"
			case "empty_variable":
				e[0] = "HOME="
				want = "environment value differs for HOME"
			}
			run(t, a, e, want)
		})
	}
}

func TestFakeClaudeReplay(t *testing.T) {
	for _, capture := range []string{"t01-task", "t04-parallel", "t07-mixed", "derived-no-result", "derived-non-json-line", "derived-timeout"} {
		t.Run(strings.ReplaceAll(capture, "-", "_"), func(t *testing.T) { exerciseFakeReplay(t, capture, false) })
	}
	t.Run("copied_bundle", func(t *testing.T) { exerciseFakeReplay(t, "t01-task", true) })
}
func exerciseFakeReplay(t *testing.T, capture string, copyBundle bool) {
	t.Helper()
	dir := t.TempDir()
	captureDir := fakeCapture(t, capture)
	controlLog := filepath.Join(dir, "control.jsonl")
	bin := installFakeClaude(t, dir, captureDir, nil, "version", controlLog)
	if copyBundle {
		destination := filepath.Join(t.TempDir(), "Claude.app")
		source := filepath.Join(dir, "Claude.app")
		err := filepath.WalkDir(source, func(path string, entry os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			rel, err := filepath.Rel(source, path)
			if err != nil {
				return err
			}
			target := filepath.Join(destination, rel)
			if entry.IsDir() {
				return os.MkdirAll(target, 0700)
			}
			info, err := entry.Info()
			if err != nil {
				return err
			}
			copyFakeFile(t, path, target, info.Mode().Perm())
			return nil
		})
		if err != nil {
			t.Fatal(err)
		}
		bin = filepath.Join(destination, "Contents", "MacOS", "claude")
	}
	args, environment := fakeLaunch(t, dir)
	cmd := fakeCommand(t, bin, args, environment)
	input, err := cmd.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	stderrPath := filepath.Join(dir, "stderr")
	stderr, err := os.OpenFile(stderrPath, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := stderr.Close(); err != nil {
			t.Error(err)
		}
	})
	cmd.Stderr = stderr
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if err := input.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
		if !waited {
			if err := cmd.Process.Kill(); err != nil && !strings.Contains(err.Error(), "already finished") {
				t.Error(err)
			}
			if err := cmd.Wait(); err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Error(err)
				}
			}
		}
	})
	lines := bufio.NewScanner(output)
	lines.Buffer(make([]byte, 4096), 64<<20)
	controls, err := os.ReadFile(filepath.Join(captureDir, "control.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var expectedLog []map[string]string
	for i, line := range bytes.Split(bytes.TrimSpace(controls), []byte("\n")) {
		var entry struct {
			Request  string `json:"request"`
			Response struct {
				Type     string         `json:"type"`
				Response map[string]any `json:"response"`
			} `json:"response"`
		}
		if err = json.Unmarshal(line, &entry); err != nil {
			t.Fatal(err)
		}
		id := fmt.Sprintf("pql-%032x", i+1)
		if err = json.NewEncoder(input).Encode(map[string]any{"type": "control_request", "request_id": id, "request": map[string]string{"subtype": entry.Request}}); err != nil {
			t.Fatal(err)
		}
		if !lines.Scan() {
			t.Fatalf("control reply missing: %v", lines.Err())
		}
		var got struct {
			Type     string         `json:"type"`
			Response map[string]any `json:"response"`
		}
		if err = json.Unmarshal(lines.Bytes(), &got); err != nil {
			t.Fatal(err)
		}
		entry.Response.Response["request_id"] = id
		if i == 0 {
			var expected struct {
				Stderr string `json:"stderr"`
			}
			metaBytes, err := os.ReadFile(filepath.Join(captureDir, "meta.json"))
			if err != nil {
				t.Fatal(err)
			}
			if err = json.Unmarshal(metaBytes, &expected); err != nil {
				t.Fatal(err)
			}
			earlyStderr, err := os.ReadFile(stderrPath)
			if err != nil {
				t.Fatal(err)
			}
			if string(earlyStderr) != expected.Stderr {
				t.Fatal("stderr was not written before control replies")
			}
			opening, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
			if err != nil {
				t.Fatal("helper was not started before first control reply")
			}
			if !bytes.Contains(opening, []byte(`"method":"tools/list"`)) {
				t.Fatal("helper negotiation not finished before control reply")
			}
		}
		if !reflect.DeepEqual(got, entry.Response) {
			t.Fatal("control reply differs from capture with current request id")
		}
		expectedLog = append(expectedLog, map[string]string{"request_id": id, "subtype": entry.Request})
	}
	logBytes, err := os.ReadFile(controlLog)
	if err != nil {
		t.Fatal(err)
	}
	var gotLog []map[string]string
	dec := json.NewDecoder(bytes.NewReader(logBytes))
	for {
		var row map[string]string
		err = dec.Decode(&row)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		gotLog = append(gotLog, row)
	}
	if !reflect.DeepEqual(gotLog, expectedLog) {
		t.Fatal("control log differs")
	}
	if err = json.NewEncoder(input).Encode(map[string]any{"type": "user", "message": map[string]string{"role": "user", "content": "synthetic prompt"}}); err != nil {
		t.Fatal(err)
	}
	stream, err := os.ReadFile(filepath.Join(captureDir, "stream.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	streamLines := bytes.Split(bytes.TrimSuffix(stream, []byte("\n")), []byte("\n"))
	pending := false
	releasedCalls := 0
	next := make(chan bool, 1)
	for i, want := range streamLines {
		if pending {
			if !<-next {
				t.Fatal("stream ended after tool use")
			}
			pending = false
		} else if !lines.Scan() {
			t.Fatalf("stream line missing: %v", lines.Err())
		}
		if !bytes.Equal(lines.Bytes(), want) {
			t.Fatal("stream line differs")
		}
		var event struct {
			Message struct {
				Content []struct {
					Type, Name string
					Input      json.RawMessage
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(want, &event) != nil {
			continue
		}
		blocks := 0
		for _, block := range event.Message.Content {
			if block.Type == "tool_use" && strings.HasPrefix(block.Name, "mcp__service__") {
				blocks++
			}
		}
		if blocks > 0 && i+1 < len(streamLines) {
			go func() { next <- lines.Scan() }()
			pending = true
		}
		for j := 0; j < blocks; j++ {
			releasedCalls++
			waitFakeCall(t, filepath.Join(dir, "calls.jsonl"), releasedCalls)
			if pending {
				select {
				case <-next:
					t.Fatal("stream advanced before helper replied")
				case <-time.After(20 * time.Millisecond):
				}
			}
			writeFakeFile(t, filepath.Join(dir, fmt.Sprintf("release_%d", releasedCalls)), nil, 0600)
		}
	}

	var meta struct {
		StreamEnd string `json:"stream_end"`
		ExitCode  *int   `json:"exit_code"`
		Stderr    string `json:"stderr"`
	}
	data, err := os.ReadFile(filepath.Join(captureDir, "meta.json"))
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &meta); err != nil {
		t.Fatal(err)
	}
	if meta.StreamEnd == "never" {
		done := make(chan error, 1)
		go func() { done <- cmd.Wait() }()
		select {
		case err = <-done:
			waited = true
			t.Fatalf("never capture exited: %v", err)
		case <-time.After(75 * time.Millisecond):
		}
		if err = cmd.Process.Kill(); err != nil {
			t.Fatal(err)
		}
		if err = <-done; err == nil {
			t.Fatal("stopped never process exited successfully")
		}
		waited = true
	} else {
		if lines.Scan() {
			t.Fatal("unexpected extra stream line")
		}
		if err = lines.Err(); err != nil {
			t.Fatal(err)
		}
		err = cmd.Wait()
		waited = true
		if cmd.ProcessState.ExitCode() != *meta.ExitCode {
			t.Fatalf("exit: %v", err)
		}
	}
	stderrBytes, err := os.ReadFile(stderrPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(stderrBytes) != meta.Stderr {
		t.Fatal("stderr differs")
	}
	calls, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	var methods []string
	dec = json.NewDecoder(bytes.NewReader(calls))
	last := 0
	actualCalls := 0
	type toolCall struct {
		Name      string
		Arguments json.RawMessage
	}
	var expectedTools, gotTools []toolCall
	for _, line := range bytes.Split(stream, []byte("\n")) {
		var event struct {
			Message struct {
				Content []struct {
					Type, Name string
					Input      json.RawMessage
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(line, &event) != nil {
			continue
		}
		for _, block := range event.Message.Content {
			if block.Type == "tool_use" && strings.HasPrefix(block.Name, "mcp__service__") {
				expectedTools = append(expectedTools, toolCall{strings.TrimPrefix(block.Name, "mcp__service__"), block.Input})
			}
		}
	}
	for {
		var row struct {
			Method      string
			Order       int
			Credentials []string
			Params      struct {
				Name      string
				Arguments json.RawMessage
			}
		}
		err = dec.Decode(&row)
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if row.Order != last+1 {
			t.Fatal("helper order differs")
		}
		last = row.Order
		methods = append(methods, row.Method)
		if row.Credentials == nil || len(row.Credentials) != 0 {
			t.Fatal("helper credential check missing or credential present")
		}
		if row.Method == "tools/call" {
			actualCalls++
			gotTools = append(gotTools, toolCall{row.Params.Name, row.Params.Arguments})
			if row.Params.Name == "" || row.Params.Arguments == nil {
				t.Fatal("tool call lost parameters")
			}
		}
	}
	if len(methods) < 3 || !reflect.DeepEqual(methods[:3], []string{"initialize", "notifications/initialized", "tools/list"}) {
		t.Fatal("helper opening differs")
	}
	if !reflect.DeepEqual(gotTools, expectedTools) {
		t.Fatal("helper calls differ from captured names, arguments or order")
	}
	expectedCalls := bytes.Count(stream, []byte(`"type":"tool_use"`))
	if actualCalls != expectedCalls {
		t.Fatalf("tool calls: got %d want %d", actualCalls, expectedCalls)
	}
}

func waitFakeCall(t *testing.T, path string, count int) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(path)
		if err != nil && !os.IsNotExist(err) {
			t.Fatal(err)
		}
		// An append in progress is ignored until its newline is visible.
		complete := data[:bytes.LastIndexByte(data, '\n')+1]
		if bytes.Count(complete, []byte(`"method":"tools/call"`)) >= count {
			return
		}
		time.Sleep(time.Millisecond)
	}
	t.Fatal("helper tool call missing")
}
