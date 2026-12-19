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
	"slices"
	"strconv"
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

// fakeResourcesMarker ends a plain-file fake and names the directory that holds
// its configuration; the fake program reads it the same way.
const fakeResourcesMarker = "\nPQL-FAKE-RESOURCES:"

// fakeResourcesFromMarker returns the directory the marker at the end of a
// plain-file fake names. It reads only the last 4096 bytes, as the fake does:
// the fake's own program holds the marker text.
func fakeResourcesFromMarker(raw []byte) (string, bool) {
	tail := string(raw[max(len(raw)-4096, 0):])
	if at := strings.LastIndex(tail, fakeResourcesMarker); at >= 0 {
		return strings.TrimSuffix(tail[at+len(fakeResourcesMarker):], "\n"), true
	}
	return "", false
}

// markFakeResources appends the marker to a plain-file fake.
func markFakeResources(t *testing.T, path, resources string) {
	t.Helper()
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = file.WriteString(fakeResourcesMarker + resources + "\n"); err != nil {
		t.Fatal(err)
	}
	if err = file.Close(); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if got, ok := fakeResourcesFromMarker(raw); !ok || got != resources {
		t.Fatalf("marker names %q, want %q", got, resources)
	}
}

var (
	fakeResourcesMutex  sync.Mutex
	fakeResourcesByTest = map[string]string{}
)

// fakeResourcesFor returns one configuration directory per test. Every fake the
// test installs names the same directory, so the executables stay byte-identical
// and a launch record from one invocation still carries the digest the test
// expects of the next. Installs within a test never overlap.
func fakeResourcesFor(t *testing.T) string {
	t.Helper()
	fakeResourcesMutex.Lock()
	defer fakeResourcesMutex.Unlock()
	if directory, ok := fakeResourcesByTest[t.Name()]; ok {
		return directory
	}
	directory := t.TempDir()
	fakeResourcesByTest[t.Name()] = directory
	name := t.Name()
	t.Cleanup(func() {
		fakeResourcesMutex.Lock()
		defer fakeResourcesMutex.Unlock()
		delete(fakeResourcesByTest, name)
	})
	return directory
}

// installFakeClaude creates a plain-file fake Claude Code, outside any
// application bundle, and returns its path. A bundle makes macOS stall every
// other process start for as long as a copy of it runs, so only the tests that
// are about the bundle use installFakeClaudeBundle.
func installFakeClaude(t *testing.T, dir, capture string, edits []string, version, log string, credentials ...string) string {
	t.Helper()
	return installFakeClaudeAs(t, false, dir, capture, edits, version, log, credentials...)
}

// reinstallFakeClaude is installFakeClaude for a test that installs a second fake
// on purpose and wants it to replace the configuration the first one wrote.
func reinstallFakeClaude(t *testing.T, dir, capture string, edits []string, version, log string, credentials ...string) string {
	t.Helper()
	return installFakeClaudeAs(t, true, dir, capture, edits, version, log, credentials...)
}

func installFakeClaudeAs(t *testing.T, replace bool, dir, capture string, edits []string, version, log string, credentials ...string) string {
	t.Helper()
	binary, _ := fakeClaudePrograms(t)
	bin, resources := filepath.Join(dir, "bin"), fakeResourcesFor(t)
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	installed := filepath.Join(bin, "claude")
	copyFakeFile(t, binary, installed, 0700)
	markFakeResources(t, installed, resources)
	writeFakeConfiguration(t, replace, resources, capture, edits, version, log, credentials)
	return installed
}

// installFakeClaudeBundle creates the fake in a bundle with a valid Info.plist
// and a PATH entry that links to it.
func installFakeClaudeBundle(t *testing.T, dir, capture string, edits []string, version, log string, credentials ...string) string {
	t.Helper()
	binary, _ := fakeClaudePrograms(t)
	contents := filepath.Join(dir, "Claude.app", "Contents")
	for _, name := range []string{"MacOS", "Resources"} {
		if err := os.MkdirAll(filepath.Join(contents, name), 0700); err != nil {
			t.Fatal(err)
		}
	}
	copyFakeFile(t, binary, filepath.Join(contents, "MacOS", "claude"), 0700)
	writeFakeFile(t, filepath.Join(contents, "Info.plist"), []byte(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0"><dict><key>CFBundleExecutable</key><string>claude</string><key>CFBundleIdentifier</key><string>org.example.synthetic-claude</string><key>CFBundlePackageType</key><string>APPL</string></dict></plist>
`), 0600)
	writeFakeConfiguration(t, false, filepath.Join(contents, "Resources"), capture, edits, version, log, credentials)
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0700); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(bin, "claude")
	if err := os.Symlink(filepath.Join("..", "Claude.app", "Contents", "MacOS", "claude"), link); err != nil {
		t.Fatal(err)
	}
	return link
}

// writeFakeConfiguration writes the fake's configuration file. Installs in one
// test share a directory, so a second write with different bytes would change an
// earlier fake without a word; it fails the test unless replace is set.
func writeFakeConfiguration(t *testing.T, replace bool, resources, capture string, edits []string, version, log string, credentials []string) {
	t.Helper()
	credential := "synthetic-claude-credential"
	if len(credentials) > 0 {
		credential = credentials[0]
	}
	data, err := json.Marshal(map[string]any{"credential": credential, "capture": capture, "edits": edits, "version": version, "control_log": log})
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(resources, "fake-claude.json")
	if existing, readErr := os.ReadFile(path); readErr == nil && !replace && !bytes.Equal(existing, data) {
		t.Fatalf("fake configuration in %s already holds different bytes; a second install in one test must say it replaces them", resources)
	}
	writeFakeFile(t, path, data, 0600)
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
	bin := installFakeClaudeBundle(t, dir, fakeCapture(t, "t01-task"), nil, "configured version", filepath.Join(dir, "control"))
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
func TestFakeClaudeUnknownEdit(t *testing.T) {
	positiveDir := t.TempDir()
	positive := installFakeClaude(t, positiveDir, fakeCapture(t, "t01-task"), nil, "version", filepath.Join(positiveDir, "control"))
	out, err := fakeCommand(t, positive, []string{"--version"}, []string{}).Output()
	if err != nil || string(out) != "version\n" {
		t.Fatal("unknown edit positive control failed")
	}
	dir := t.TempDir()
	bin := reinstallFakeClaude(t, dir, fakeCapture(t, "t01-task"), []string{"unknown_edit"}, "version", filepath.Join(dir, "control"))
	out, err = fakeCommand(t, bin, []string{"--version"}, []string{}).CombinedOutput()
	if err == nil || !strings.Contains(string(out), `unsupported edit "unknown_edit"`) {
		t.Fatal("unknown edit was not refused")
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
	for _, name := range []string{"added_argument", "missing_argument", "reordered_argument", "added_variable", "missing_variable", "fixed_variable", "empty_variable", "wrong_credential"} {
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
			case "wrong_credential":
				e[3] = "CLAUDE_CODE_OAUTH_TOKEN=synthetic-wrong-credential"
				want = "environment value differs for CLAUDE_CODE_OAUTH_TOKEN"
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
	install := installFakeClaude
	if copyBundle {
		install = installFakeClaudeBundle
	}
	bin := install(t, dir, captureDir, nil, "version", controlLog)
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

// Expected fields below are taken from corpus-inputs.md and the sealed capture,
// independently of the fake executable's edit dispatch and encoders.
type fakeEditRun struct {
	controls      []map[string]any
	stream        [][]byte
	stderr        []byte
	calls         []map[string]any
	overflowBytes int64
}

func readFakeObject(t *testing.T, data []byte) map[string]any {
	t.Helper()
	var value map[string]any
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	if err := dec.Decode(&value); err != nil {
		t.Fatal(err)
	}
	return value
}
func fakeCaptureLines(t *testing.T, name string) [][]byte {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(fakeCapture(t, "t01-task"), name))
	if err != nil {
		t.Fatal(err)
	}
	return bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n"))
}

// fakeStopAfterStderr waits until the fake has written the credential to the
// stderr file, then proves the fake waits to be stopped, and stops it. For
// fakeStopQuiet after the credential the fake must still be running and must
// have written no stdout byte; a fake that exits right after the credential, or
// writes a stream line, fails here. stdout is the pipe behind reader.
func fakeStopAfterStderr(t *testing.T, cmd *exec.Cmd, stderrPath string, stdout io.ReadCloser, reader *bufio.Reader) {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		data, err := os.ReadFile(stderrPath)
		if err != nil {
			t.Fatal(err)
		}
		if bytes.Contains(data, []byte("synthetic-claude-credential")) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("credential never reached stderr")
		}
		time.Sleep(time.Millisecond)
	}
	// An exited, unreaped fake is a zombie that still answers signal 0, and the
	// caller reaps it later, so the check reads the process state instead.
	// A read on the stdout pipe that times out shows the pipe open and silent.
	deadliner, ok := stdout.(interface{ SetReadDeadline(time.Time) error })
	if !ok {
		t.Fatal("stdout pipe has no read deadline")
	}
	if err := deadliner.SetReadDeadline(time.Now().Add(fakeStopQuiet)); err != nil {
		t.Fatal(err)
	}
	peeked, peekErr := reader.Peek(1)
	switch {
	case len(peeked) > 0:
		t.Fatal("fake wrote stdout after the stderr credential")
	case errors.Is(peekErr, os.ErrDeadlineExceeded):
	case errors.Is(peekErr, io.EOF):
		t.Fatal("fake exited before it was stopped")
	default:
		t.Fatalf("stdout after the stderr credential: %v", peekErr)
	}
	if err := deadliner.SetReadDeadline(time.Time{}); err != nil {
		t.Fatal(err)
	}
	state, err := exec.Command("ps", "-o", "stat=", "-p", strconv.Itoa(cmd.Process.Pid)).Output()
	if err != nil || strings.TrimSpace(string(state)) == "" || strings.HasPrefix(strings.TrimSpace(string(state)), "Z") {
		t.Fatalf("fake exited before it was stopped: state %q err %v", state, err)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
}

// fakeStopQuiet is how long the fake must stay running and silent after its
// stderr credential before a test stops it.
const fakeStopQuiet = 300 * time.Millisecond

func runFakeEdit(t *testing.T, edits []string, overflow bool) fakeEditRun {
	t.Helper()
	dir := t.TempDir()
	// A test may run several edit sets in turn, each replacing the last one's configuration.
	bin := reinstallFakeClaude(t, dir, fakeCapture(t, "t01-task"), edits, "2.1.346 (Claude Code)", filepath.Join(dir, "control"))
	args, environment := fakeLaunch(t, dir)
	releases := 1
	for _, edit := range edits {
		switch edit {
		case "tool_uses":
			releases = 4097
		case "unjournaled_tool_use", "unjournaled_error", "unjournaled_unsent", "identical_rejected_first":
			if releases < 2 {
				releases = 2
			}
		}
	}
	for i := 1; i <= releases; i++ {
		writeFakeFile(t, filepath.Join(dir, fmt.Sprintf("release_%d", i)), nil, 0600)
	}
	cmd := fakeCommand(t, bin, args, environment)
	var input bytes.Buffer
	for i, line := range fakeCaptureLines(t, "control.jsonl") {
		request := fakeValue[string](t, readFakeObject(t, line)["request"])
		if err := json.NewEncoder(&input).Encode(map[string]any{"type": "control_request", "request_id": fmt.Sprintf("pql-%032x", i+1), "request": map[string]string{"subtype": request}}); err != nil {
			t.Fatal(err)
		}
	}
	input.WriteString("{\"type\":\"user\"}\n")
	cmd.Stdin = &input
	var stderr bytes.Buffer
	stderrPath := filepath.Join(dir, "stderr")
	stops := slices.Contains(edits, "credential_stderr")
	if stops {
		file, createErr := os.Create(stderrPath)
		if createErr != nil {
			t.Fatal(createErr)
		}
		t.Cleanup(func() {
			if closeErr := file.Close(); closeErr != nil {
				t.Error(closeErr)
			}
		})
		cmd.Stderr = file
	} else {
		cmd.Stderr = &stderr
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	if err = cmd.Start(); err != nil {
		t.Fatal(err)
	}
	waited := false
	t.Cleanup(func() {
		if !waited {
			if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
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
	reader := bufio.NewReaderSize(stdout, 32768)
	var got fakeEditRun
	for range fakeCaptureLines(t, "control.jsonl") {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		got.controls = append(got.controls, readFakeObject(t, line))
	}
	if overflow {
		// Count one line in bounded chunks; never retain a second large copy.
		for {
			chunk, err := reader.ReadSlice('\n')
			got.overflowBytes += int64(len(chunk))
			if err == bufio.ErrBufferFull {
				continue
			}
			if err != nil {
				t.Fatal(err)
			}
			break
		}
		if _, err := reader.ReadByte(); err != io.EOF {
			t.Fatal("overflow stream has extra bytes")
		}
	} else {
		if stops {
			// The credential arrives before stream line 0 and the fake then
			// waits to be stopped, so no stream line may follow it.
			fakeStopAfterStderr(t, cmd, stderrPath, stdout, reader)
		}
		for {
			line, err := reader.ReadBytes('\n')
			if err == io.EOF {
				if len(line) != 0 {
					t.Fatal("unterminated stream")
				}
				break
			}
			if err != nil {
				t.Fatal(err)
			}
			got.stream = append(got.stream, bytes.TrimSuffix(line, []byte("\n")))
		}
	}
	err = cmd.Wait()
	waited = true
	if stops {
		var exit *exec.ExitError
		if !errors.As(err, &exit) {
			t.Fatal("stopped fake did not end by the stop", err)
		}
		stderrData, readErr := os.ReadFile(stderrPath)
		if readErr != nil {
			t.Fatal(readErr)
		}
		stderr.Write(stderrData)
	} else if err != nil {
		t.Fatal("fake edit run failed", err)
	}
	got.stderr = stderr.Bytes()
	calls, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range bytes.Split(bytes.TrimSpace(calls), []byte("\n")) {
		got.calls = append(got.calls, readFakeObject(t, line))
	}
	return got
}
func fakeReplyBody(t *testing.T, reply map[string]any) map[string]any {
	return fakeValue[map[string]any](t, fakeValue[map[string]any](t, reply["response"])["response"])
}
func fakeBlocks(t *testing.T, value map[string]any) []any {
	message, ok := value["message"].(map[string]any)
	if !ok {
		return nil
	}
	blocks, ok := message["content"].([]any)
	if !ok {
		return nil
	}
	return blocks
}
func TestFakeClaudeControlEdits(t *testing.T) {
	baseline := runFakeEdit(t, nil, false)
	capture := fakeCaptureLines(t, "control.jsonl")
	for i, line := range capture {
		expected := fakeValue[map[string]any](t, readFakeObject(t, line)["response"])
		fakeValue[map[string]any](t, expected["response"])["request_id"] = fmt.Sprintf("pql-%032x", i+1)
		if !reflect.DeepEqual(baseline.controls[i], expected) {
			t.Fatal("baseline control differs from capture")
		}
	}
	for _, row := range []struct {
		name   string
		index  int
		change func(map[string]any)
	}{
		{"extra_server", 2, func(b map[string]any) {
			servers := fakeValue[[]any](t, b["mcpServers"])
			b["mcpServers"] = append(servers, servers[0])
		}},
		{"not_connected", 2, func(b map[string]any) {
			fakeValue[map[string]any](t, fakeValue[[]any](t, b["mcpServers"])[0])["status"] = "pending"
		}},
		{"tool_mismatch", 2, func(b map[string]any) {
			server := fakeValue[map[string]any](t, fakeValue[[]any](t, b["mcpServers"])[0])
			tools := fakeValue[[]any](t, server["tools"])
			server["tools"] = tools[:len(tools)-1]
		}},
		{"nonbuiltin_command", 0, func(b map[string]any) {
			fakeValue[map[string]any](t, fakeValue[[]any](t, b["commands"])[0])["builtin"] = false
		}},
		{"output_style", 0, func(b map[string]any) { b["output_style"] = "custom" }},
		{"control_permission_mode", 0, func(b map[string]any) { b["current_permission_mode"] = "dontAsk" }},
		{"credential_control", 0, func(b map[string]any) { b["credential"] = "synthetic-claude-credential" }},
		{"model_absent", 0, func(b map[string]any) { b["models"] = []any{} }},
		{"extra_mcp_tool", 3, func(b map[string]any) {
			tools := fakeValue[[]any](t, b["mcpTools"])
			extra := map[string]any{}
			for k, v := range fakeValue[map[string]any](t, tools[0]) {
				extra[k] = v
			}
			extra["name"] = "mcp__service__not_served"
			extra["tokens"] = json.Number("0")
			b["mcpTools"] = append(tools, extra)
		}},
		{"missing_mcp_tool", 3, func(b map[string]any) { b["mcpTools"] = fakeValue[[]any](t, b["mcpTools"])[1:] }},
		{"builtin_tools", 3, func(b map[string]any) { b["tools"] = []any{map[string]any{"name": "Read"}} }},
		{"unknown_category", 3, func(b map[string]any) {
			b["categories"] = append(fakeValue[[]any](t, b["categories"]), map[string]any{"id": "other", "tokens": json.Number("0")})
		}},
		{"context_agents", 3, func(b map[string]any) { b["agents"] = []any{map[string]any{"name": "synthetic-agent"}} }},
		{"foreign_instructions", 3, func(b map[string]any) { b["mcpInstructions"] = []any{map[string]any{"serverName": "other"}} }},
		{"unexpected_instructions", 3, func(b map[string]any) { b["mcpInstructions"] = []any{map[string]any{"serverName": "service"}} }},
		{"tool_search", 3, func(b map[string]any) { fakeValue[map[string]any](t, b["toolSearch"])["enabled"] = true }},
		{"deferred_tools", 3, func(b map[string]any) {
			fakeValue[map[string]any](t, fakeValue[[]any](t, b["categories"])[1])["tokens"] = json.Number("1")
		}},
		// The capture has a token sum of 4342: ceil(0.95 * 4342) - 1 = 4124.
		{"token_sum", 3, func(b map[string]any) {
			fakeValue[map[string]any](t, fakeValue[[]any](t, b["categories"])[1])["tokens"] = json.Number("4124")
		}},
		{"extension", 3, func(b map[string]any) {
			b["memoryFiles"] = append(fakeValue[[]any](t, b["memoryFiles"]), map[string]any{"path": "/synthetic/instruction"})
		}},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := runFakeEdit(t, []string{row.name}, false)
			for i, line := range capture {
				expected := fakeValue[map[string]any](t, readFakeObject(t, line)["response"])
				fakeValue[map[string]any](t, expected["response"])["request_id"] = fmt.Sprintf("pql-%032x", i+1)
				if i == row.index {
					row.change(fakeReplyBody(t, expected))
				}
				if !reflect.DeepEqual(got.controls[i], expected) {
					t.Fatalf("control %d differs from specified edit", i)
				}
			}
			if reflect.DeepEqual(got.controls, baseline.controls) {
				t.Fatal("edit did not change control")
			}
			if !reflect.DeepEqual(got.stream, baseline.stream) || !bytes.Equal(got.stderr, baseline.stderr) || !reflect.DeepEqual(got.calls, baseline.calls) {
				t.Fatal("control edit changed stream, stderr or journal")
			}
		})
	}
}

func TestFakeClaudeStreamEdits(t *testing.T) {
	baseline := runFakeEdit(t, nil, false)
	captured := fakeCaptureLines(t, "stream.jsonl")
	if !reflect.DeepEqual(baseline.stream, captured) {
		t.Fatal("baseline stream differs from capture bytes")
	}
	for _, name := range []string{"credential_result", "credential_stderr", "permission_denial", "error_over_limit", "echoed_session", "lifetime_token", "double_upstream", "newer_version", "second_helper", "unjournaled_tool_use", "unjournaled_error", "unjournaled_unsent", "identical_rejected_first"} {
		t.Run(name, func(t *testing.T) {
			got := runFakeEdit(t, []string{name}, false)
			if !reflect.DeepEqual(got.controls, baseline.controls) {
				t.Fatal("stream edit changed controls")
			}
			expected := append([][]byte{}, captured...)
			changed := map[int]bool{}
			switch name {
			case "credential_result", "error_over_limit", "lifetime_token":
				value := readFakeObject(t, expected[5])
				block := fakeValue[map[string]any](t, fakeBlocks(t, value)[0])
				switch name {
				case "credential_result":
					block["content"] = "synthetic-claude-credential"
				case "error_over_limit":
					block["content"] = []any{map[string]any{"type": "text", "text": "The tool's result was too large to return."}}
					block["is_error"] = true
				case "lifetime_token":
					block["content"] = []any{map[string]any{"type": "text", "text": "synthetic-issued-session"}}
				}
				expected[5] = mustFakeJSON(t, value)
				changed[5] = true
			case "echoed_session":
				value := readFakeObject(t, expected[4])
				fakeValue[map[string]any](t, fakeBlocks(t, value)[0])["input"] = map[string]any{"token": "synthetic-issued-session"}
				expected[4] = mustFakeJSON(t, value)
				changed[4] = true
			case "permission_denial":
				value := readFakeObject(t, expected[8])
				value["permission_denials"] = []any{map[string]any{"tool_name": "mcp__service__echo_result"}}
				expected[8] = mustFakeJSON(t, value)
				changed[8] = true
			case "unjournaled_tool_use", "unjournaled_error", "unjournaled_unsent", "identical_rejected_first":
				value := readFakeObject(t, expected[4])
				blocks := fakeBlocks(t, value)
				extra := map[string]any{"type": "tool_use", "id": "toolu_synthetic_0001_extra", "name": "mcp__service__echo_result", "input": map[string]any{}, "caller": map[string]any{"type": "direct"}}
				if name == "identical_rejected_first" {
					extra["id"] = "toolu_synthetic_0001_rejected"
					blocks = append([]any{extra}, blocks...)
				} else {
					blocks = append(blocks, extra)
				}
				fakeValue[map[string]any](t, value["message"])["content"] = blocks
				expected[4] = mustFakeJSON(t, value)
				changed[4] = true
				if name != "unjournaled_unsent" {
					result := mustFakeJSON(t, map[string]any{"type": "user", "message": map[string]any{"content": []any{map[string]any{"type": "tool_result", "tool_use_id": extra["id"], "is_error": name != "unjournaled_tool_use", "content": []any{}}}}})
					expected = append(expected[:5], append([][]byte{result}, expected[5:]...)...)
					changed[5] = true
				}
			}
			if name == "credential_stderr" {
				// The credential arrives before stream line 0, and no line follows it.
				expected = nil
			}
			if len(got.stream) != len(expected) {
				t.Fatal("stream line count differs")
			}
			for i, line := range expected {
				if changed[i] {
					if !reflect.DeepEqual(readFakeObject(t, got.stream[i]), readFakeObject(t, line)) {
						t.Fatalf("edited line %d differs", i)
					}
				} else if !bytes.Equal(got.stream[i], line) {
					t.Fatalf("untouched line %d changed bytes", i)
				}
			}
			wantStderr := baseline.stderr
			if name == "credential_stderr" {
				wantStderr = append(append([]byte{}, wantStderr...), []byte("synthetic-claude-credential")...)
			}
			if !bytes.Equal(got.stderr, wantStderr) {
				t.Fatalf("stderr differs: %q vs %q", got.stderr, wantStderr)
			}
			if name == "second_helper" {
				if len(got.calls) != 7 {
					t.Fatal("second helper did not negotiate")
				}
				want := []string{"initialize", "notifications/initialized", "tools/list", "initialize", "notifications/initialized", "tools/list", "tools/call"}
				for i, call := range got.calls {
					if call["method"] != want[i] {
						t.Fatal("second helper order differs")
					}
				}
			} else {
				expectedCalls := baseline.calls
				if name == "echoed_session" {
					expectedCalls = make([]map[string]any, len(baseline.calls))
					for i, call := range baseline.calls {
						expectedCalls[i] = readFakeObject(t, mustFakeJSON(t, call))
					}
					fakeValue[map[string]any](t, expectedCalls[3]["params"])["arguments"] = map[string]any{"token": "synthetic-issued-session"}
				}
				if name == "credential_stderr" {
					// No stream line is replayed, so no tool call is made.
					expectedCalls = slices.DeleteFunc(slices.Clone(baseline.calls), func(call map[string]any) bool { return call["method"] == "tools/call" })
				}
				if !reflect.DeepEqual(got.calls, expectedCalls) {
					t.Fatal("journal differs")
				}
			}
			if name == "newer_version" {
				dir := t.TempDir()
				bin := reinstallFakeClaude(t, dir, fakeCapture(t, "t01-task"), []string{name}, "2.1.346 (Claude Code)", filepath.Join(dir, "control"))
				out, err := fakeCommand(t, bin, []string{"--version"}, []string{}).Output()
				if err != nil || string(out) != "2.1.347 (Claude Code)\n" {
					t.Fatal("edited version differs")
				}
			}
		})
	}
}
func mustFakeJSON(t *testing.T, value any) []byte {
	t.Helper()
	data, err := json.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	return data
}
func TestFakeClaudeGeneratedEdits(t *testing.T) {
	baseline := runFakeEdit(t, nil, false)
	for _, line := range baseline.stream {
		if len(line) > 67108864 {
			t.Fatal("baseline crosses stream bound")
		}
	}
	t.Run("tool_uses", func(t *testing.T) {
		got := runFakeEdit(t, []string{"tool_uses"}, false)
		if len(got.stream) != 1 {
			t.Fatal("generated stream is not one message")
		}
		value := readFakeObject(t, got.stream[0])
		blocks := fakeBlocks(t, value)
		if len(blocks) != 4097 {
			t.Fatal("generated tool count differs")
		}
		original := readFakeObject(t, fakeCaptureLines(t, "stream.jsonl")[4])
		originalBlock := fakeValue[map[string]any](t, fakeBlocks(t, original)[0])
		for i, item := range blocks {
			block := fakeValue[map[string]any](t, item)
			if block["id"] != fmt.Sprintf("toolu_generated_%d", i) {
				t.Fatal("generated id differs")
			}
			delete(block, "id")
			expected := map[string]any{"type": "tool_use", "name": "mcp__service__echo_result", "input": map[string]any{}, "caller": map[string]any{"type": "direct"}}
			if !reflect.DeepEqual(block, expected) {
				t.Fatal("generated tool differs from capture")
			}
		}
		if originalBlock["id"] != "toolu_synthetic_0001" {
			t.Fatal("unexpected capture")
		}
		delete(fakeValue[map[string]any](t, value["message"]), "content")
		delete(fakeValue[map[string]any](t, original["message"]), "content")
		if !reflect.DeepEqual(value, original) {
			t.Fatal("generated assistant envelope changed")
		}
		if len(got.calls) != 4100 {
			t.Fatal("generated uses were not all sent to helper")
		}
		for _, call := range got.calls[3:] {
			if !reflect.DeepEqual(call["params"], baseline.calls[3]["params"]) {
				t.Fatal("generated call differs")
			}
		}
		if !reflect.DeepEqual(got.controls, baseline.controls) || !bytes.Equal(got.stderr, baseline.stderr) {
			t.Fatal("generated stream changed other output")
		}
	})
	t.Run("stream_overflow", func(t *testing.T) {
		got := runFakeEdit(t, []string{"stream_overflow"}, true)
		if got.overflowBytes <= 67108865 {
			t.Fatal("generated JSON line is not larger than 67108864 bytes")
		}
		if len(got.calls) != 3 {
			t.Fatal("overflow generated helper calls")
		}
		if !reflect.DeepEqual(got.controls, baseline.controls) || !bytes.Equal(got.stderr, baseline.stderr) {
			t.Fatal("overflow changed other output")
		}
	})
}
func TestFakeClaudeEditOrder(t *testing.T) {
	for _, row := range []struct {
		edits  []string
		tokens string
	}{
		{[]string{"deferred_tools", "token_sum"}, "4124"},
		{[]string{"token_sum", "deferred_tools"}, "1"},
	} {
		got := runFakeEdit(t, row.edits, false)
		categories := fakeValue[[]any](t, fakeReplyBody(t, got.controls[3])["categories"])
		if fakeValue[map[string]any](t, categories[1])["tokens"] != json.Number(row.tokens) {
			t.Fatal("control edits did not apply in order")
		}
	}
	for _, row := range []struct {
		edits []string
		want  any
	}{
		{[]string{"credential_result", "lifetime_token"}, []any{map[string]any{"type": "text", "text": "synthetic-issued-session"}}},
		{[]string{"lifetime_token", "credential_result"}, "synthetic-claude-credential"},
	} {
		got := runFakeEdit(t, row.edits, false)
		block := fakeValue[map[string]any](t, fakeBlocks(t, readFakeObject(t, got.stream[5]))[0])
		if !reflect.DeepEqual(block["content"], row.want) {
			t.Fatal("stream edits did not apply in order")
		}
	}
}

func TestFakeClaudePromptEffects(t *testing.T) {
	for _, name := range []string{"credential_stderr", "second_helper"} {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			bin := installFakeClaude(t, dir, fakeCapture(t, "t01-task"), []string{name}, "version", filepath.Join(dir, "control"))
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
			stderr, err := os.Create(stderrPath)
			if err != nil {
				t.Fatal(err)
			}
			cmd.Stderr = stderr
			t.Cleanup(func() {
				if err := stderr.Close(); err != nil {
					t.Error(err)
				}
			})
			if err = cmd.Start(); err != nil {
				t.Fatal(err)
			}
			waited := false
			t.Cleanup(func() {
				if err := input.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
					t.Error(err)
				}
				if !waited {
					if err := cmd.Process.Kill(); err != nil && !errors.Is(err, os.ErrProcessDone) {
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
			reader := bufio.NewReader(output)
			for i, line := range fakeCaptureLines(t, "control.jsonl") {
				request := fakeValue[string](t, readFakeObject(t, line)["request"])
				if err = json.NewEncoder(input).Encode(map[string]any{"type": "control_request", "request_id": fmt.Sprintf("pql-%032x", i+1), "request": map[string]string{"subtype": request}}); err != nil {
					t.Fatal(err)
				}
				if _, err = reader.ReadBytes('\n'); err != nil {
					t.Fatal(err)
				}
			}
			before, err := os.ReadFile(stderrPath)
			if err != nil {
				t.Fatal(err)
			}
			metaData, err := os.ReadFile(filepath.Join(fakeCapture(t, "t01-task"), "meta.json"))
			if err != nil {
				t.Fatal(err)
			}
			meta := readFakeObject(t, metaData)
			if string(before) != meta["stderr"] {
				t.Fatal("stderr edit happened before prompt")
			}
			opening, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if bytes.Count(opening, []byte(`"method":"initialize"`)) != 1 {
				t.Fatal("extra helper started before prompt")
			}
			if err = json.NewEncoder(input).Encode(map[string]string{"type": "user"}); err != nil {
				t.Fatal(err)
			}
			stops := name == "credential_stderr"
			if stops {
				// The credential arrives before stream line 0 and no stream line follows it.
				fakeStopAfterStderr(t, cmd, stderrPath, output, reader)
				if line, readErr := reader.ReadBytes('\n'); readErr != io.EOF || len(line) != 0 {
					t.Fatal("stream line followed the stderr credential")
				}
			} else {
				first, readErr := reader.ReadBytes('\n')
				if readErr != nil {
					t.Fatal(readErr)
				}
				captured := fakeCaptureLines(t, "stream.jsonl")
				if !bytes.Equal(first, append(append([]byte{}, captured[0]...), '\n')) {
					t.Fatal("first stream line changed")
				}
			}
			after, err := os.ReadFile(stderrPath)
			if err != nil {
				t.Fatal(err)
			}
			want := fakeValue[string](t, meta["stderr"])
			if name == "credential_stderr" {
				want += "synthetic-claude-credential"
			}
			if string(after) != want {
				t.Fatalf("stderr edit missing: %q vs %q", after, want)
			}
			calls, err := os.ReadFile(filepath.Join(dir, "calls.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			helpers := 1
			if name == "second_helper" {
				helpers = 2
			}
			if bytes.Count(calls, []byte(`"method":"initialize"`)) != helpers {
				t.Fatal("helper not started after prompt")
			}
			if stops {
				err = cmd.Wait()
				waited = true
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal("stopped fake did not end by the stop", err)
				}
				return
			}
			// Release the one original tool use and drain before waiting for the fake.
			writeFakeFile(t, filepath.Join(dir, "release_1"), nil, 0600)
			if _, err = io.Copy(io.Discard, reader); err != nil {
				t.Fatal(err)
			}
			err = cmd.Wait()
			waited = true
			if err != nil {
				t.Fatal(err)
			}
		})
	}
}

func fakeValue[T any](t *testing.T, value any) T {
	t.Helper()
	result, ok := value.(T)
	if !ok {
		t.Fatalf("unexpected capture field type %T", value)
	}
	return result
}

func TestFakeClaudeConfiguredCredential(t *testing.T) {
	dir := t.TempDir()
	bin := installFakeClaude(t, dir, fakeCapture(t, "t06-no-call"), nil, "version", filepath.Join(dir, "control"), "synthetic-approved-alternative")
	args, environment := fakeLaunch(t, dir)
	environment[3] = "CLAUDE_CODE_OAUTH_TOKEN=synthetic-approved-alternative"
	run := func() ([]byte, error) {
		cmd := fakeCommand(t, bin, args, environment)
		cmd.Stdin = strings.NewReader("{\"type\":\"user\"}\n")
		return cmd.CombinedOutput()
	}
	if _, err := run(); err != nil {
		t.Fatalf("approved credential refused: %v", err)
	}
	environment[3] = "CLAUDE_CODE_OAUTH_TOKEN=synthetic-claude-credential"
	out, err := run()
	if err == nil || !strings.Contains(string(out), "environment value differs for CLAUDE_CODE_OAUTH_TOKEN") {
		t.Fatal("unapproved credential was not refused")
	}
}
