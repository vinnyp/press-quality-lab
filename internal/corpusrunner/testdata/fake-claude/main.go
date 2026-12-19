// fake-claude replays steering capture evidence without contacting a model.
package main

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

type configuration struct {
	Credential string   `json:"credential"`
	Capture    string   `json:"capture"`
	Edits      []string `json:"edits"`
	Version    string   `json:"version"`
	ControlLog string   `json:"control_log"`
}
type disposition struct {
	StreamEnd string `json:"stream_end"`
	ExitCode  *int   `json:"exit_code"`
	Stderr    string `json:"stderr"`
}
type control struct {
	Request  string `json:"request"`
	Response struct {
		Type     string                     `json:"type"`
		Response map[string]json.RawMessage `json:"response"`
	} `json:"response"`
}

func readJSON(path string, target any) error {
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, target)
}

// resourcesDirectory is where this fake keeps its configuration. A fake laid out
// in a bundle finds it beside the bundle's executable. A plain-file fake, which
// a copy of the single executable cannot carry a directory for, ends with a
// marker line that names the directory.
func resourcesDirectory(executable string) string {
	const marker = "\nPQL-FAKE-RESOURCES:"
	if data, err := os.ReadFile(executable); err == nil {
		tail := string(data[max(len(data)-4096, 0):])
		if at := strings.LastIndex(tail, marker); at >= 0 {
			return strings.TrimSuffix(tail[at+len(marker):], "\n")
		}
	}
	return filepath.Join(filepath.Dir(executable), "..", "Resources")
}

// recordLaunch appends one line, "<pid> <pgid> <start> <executable>", for this
// process to path. The pgid is the process's own group, so a reader can check
// that the process leads it. The start is spelled as the engine stores it, and
// the executable, last because its path may hold spaces, is the path this copy
// runs from. The line goes out in one write to a file opened
// for appending, so a reader sees whole lines only.
func recordLaunch(path, executable string) error {
	pid := os.Getpid()
	start, err := processStart(pid)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintf(file, "%d %d %s %s\n", pid, syscall.Getpgrp(), start, executable)
	return errors.Join(err, file.Close())
}

func main() {
	code, err := run()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 2
	}
	os.Exit(code)
}
func run() (code int, resultErr error) {
	executable, err := os.Executable()
	if err != nil {
		return 0, err
	}
	executable, err = filepath.EvalSymlinks(executable)
	if err != nil {
		return 0, err
	}
	var config configuration
	if err = readJSON(filepath.Join(resourcesDirectory(executable), "fake-claude.json"), &config); err != nil {
		return 0, err
	}
	// Reject unknown edits even for the version-only invocation.
	for _, name := range config.Edits {
		if !knownEdit(name) {
			return 0, fmt.Errorf("unsupported edit %q", name)
		}
		if name == "newer_version" {
			config.Version = "2.1.347 (Claude Code)"
		}
	}
	if !filepath.IsAbs(config.Capture) || !filepath.IsAbs(config.ControlLog) {
		return 0, errors.New("capture and control_log must be absolute")
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		for _, key := range credentials {
			if _, ok := os.LookupEnv(key); ok {
				return 0, fmt.Errorf("version environment forbids %s", key)
			}
		}
		_, err = fmt.Fprintln(os.Stdout, config.Version)
		return 0, err
	}
	// Record this launch before anything can end it, so a harness that learns the
	// process's identity does not race a fake that exits at once.
	if err = recordLaunch(config.ControlLog+".launches", executable); err != nil {
		return 0, err
	}
	capture, err := loadCapture(config.Capture, config.Edits)
	if err != nil {
		return 0, err
	}
	configPath, err := arguments(os.Args[1:])
	if err != nil {
		return 0, err
	}
	if config.Credential == "" {
		config.Credential = "synthetic-claude-credential"
	}
	if err = environment(config.Credential); err != nil {
		return 0, err
	}
	var meta disposition
	if err = readJSON(filepath.Join(config.Capture, "meta.json"), &meta); err != nil {
		return 0, err
	}
	if _, err = io.WriteString(os.Stderr, meta.Stderr); err != nil {
		return 0, err
	}
	helper, err := startHelper(configPath)
	if err != nil {
		return 0, err
	}
	defer func() { resultErr = errors.Join(resultErr, helper.close()) }()
	replyIndex := 0
	log, err := os.OpenFile(config.ControlLog, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
	if err != nil {
		return 0, err
	}
	defer func() { resultErr = errors.Join(resultErr, log.Close()) }()
	input := scanner(os.Stdin)
	for input.Scan() {
		var message struct {
			Type      string `json:"type"`
			RequestID string `json:"request_id"`
			Request   struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		if err = json.Unmarshal(input.Bytes(), &message); err != nil {
			return 0, err
		}
		if message.Type == "user" {
			if capture.secondHelper {
				second, startErr := startHelper(configPath)
				if startErr != nil {
					return 0, startErr
				}
				defer func() { resultErr = errors.Join(resultErr, second.close()) }()
			}
			if err = awaitGate(config.ControlLog); err != nil {
				return 0, err
			}
			if err = replay(capture, helper); err != nil {
				return 0, err
			}
			switch meta.StreamEnd {
			case "never":
				for {
					time.Sleep(time.Hour)
				}
			case "result", "exit":
				if meta.ExitCode == nil {
					return 0, errors.New("missing exit_code")
				}
				return *meta.ExitCode, nil
			default:
				return 0, errors.New("unknown stream_end")
			}
		}
		if message.Type != "control_request" {
			return 0, errors.New("expected control_request or user")
		}
		if err = json.NewEncoder(log).Encode(struct {
			ID      string `json:"request_id"`
			Subtype string `json:"subtype"`
		}{message.RequestID, message.Request.Subtype}); err != nil {
			return 0, err
		}
		if replyIndex >= len(capture.controls) {
			return 0, errors.New("capture control replies exhausted")
		}
		reply := capture.controls[replyIndex]
		replyIndex++
		if reply.Request != message.Request.Subtype {
			return 0, fmt.Errorf("control subtype: want %s, got %s", reply.Request, message.Request.Subtype)
		}
		id, err := json.Marshal(message.RequestID)
		if err != nil {
			return 0, err
		}
		reply.Response.Response["request_id"] = id
		if err = json.NewEncoder(os.Stdout).Encode(reply.Response); err != nil {
			return 0, err
		}
	}
	return 0, errors.Join(errors.New("input ended before prompt"), input.Err())
}

// awaitGate lets a harness place work between the prompt and the first tool
// call. It acts only when the harness created the control log's ".gate" file:
// the fake then creates ".prompt" and waits for the harness to create ".begun",
// and then records in ".passed" that it waited for it.
func awaitGate(controlLog string) error {
	if _, err := os.Stat(controlLog + ".gate"); err != nil {
		return nil
	}
	if err := os.WriteFile(controlLog+".prompt", nil, 0600); err != nil {
		return err
	}
	for range 4000 {
		if _, err := os.Stat(controlLog + ".begun"); err == nil {
			return os.WriteFile(controlLog+".passed", []byte("begun"), 0600)
		}
		time.Sleep(5 * time.Millisecond)
	}
	return errors.New("gate never opened")
}
func scanner(r io.Reader) *bufio.Scanner {
	s := bufio.NewScanner(r)
	s.Buffer(make([]byte, 4096), 64<<20)
	return s
}

// LS16 fixes the argument order; only configuration and model values vary.
func arguments(args []string) (string, error) {
	expected := []string{"-p", "--input-format", "stream-json", "--output-format", "stream-json", "--verbose", "--no-session-persistence", "--strict-mcp-config", "--mcp-config", "", "--tools", "", "--allowedTools", "mcp__service__*", "--setting-sources", "", "--max-turns", "12", "--max-budget-usd", "0.5", "--model", ""}
	if len(args) != len(expected) {
		return "", errors.New("argument count differs from LS16")
	}
	for i, want := range expected {
		if i != 9 && i != 21 && args[i] != want {
			return "", fmt.Errorf("argument %d differs from LS16", i)
		}
	}
	return args[9], nil
}

var credentials = []string{"CLAUDE_CODE_OAUTH_TOKEN", "ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN"}

// LS17 is a closed environment, constructed once per launch.
func environment(credential string) error {
	expected := map[string]string{"HOME": "", "CLAUDE_CONFIG_DIR": "", "PATH": "/usr/bin:/bin:/usr/sbin:/sbin", "CLAUDE_CODE_OAUTH_TOKEN": credential, "CLAUDE_CODE_SUBPROCESS_ENV_SCRUB": "1", "CLAUDE_CODE_DISABLE_CLAUDE_MDS": "1", "CLAUDE_CODE_DISABLE_AUTO_MEMORY": "1", "ENABLE_TOOL_SEARCH": "false", "MCP_PROTOCOL_NEGOTIATION": "legacy", "CLAUDE_CODE_MAX_RETRIES": "2", "DISABLE_AUTOUPDATER": "1", "DISABLE_TELEMETRY": "1", "DISABLE_ERROR_REPORTING": "1", "CLAUDE_CODE_DISABLE_NONESSENTIAL_TRAFFIC": "1"}
	seen := map[string]bool{}
	for _, entry := range os.Environ() {
		key, value, _ := strings.Cut(entry, "=")
		want, ok := expected[key]
		if !ok || seen[key] {
			return fmt.Errorf("unexpected or duplicate environment name %s", key)
		}
		if (want == "" && value == "") || (want != "" && value != want) {
			return fmt.Errorf("environment value differs for %s", key)
		}
		seen[key] = true
	}
	for key := range expected {
		if !seen[key] {
			return fmt.Errorf("missing environment name %s", key)
		}
	}
	return nil
}

type mcpHelper struct {
	cmd    *exec.Cmd
	input  io.WriteCloser
	output *json.Decoder
	next   int
}

func startHelper(path string) (*mcpHelper, error) {
	var config struct {
		Servers map[string]struct {
			Command string          `json:"command"`
			Args    []string        `json:"args"`
			Env     json.RawMessage `json:"env"`
		} `json:"mcpServers"`
	}
	if err := readJSON(path, &config); err != nil {
		return nil, err
	}
	service, ok := config.Servers["service"]
	if !ok || len(config.Servers) != 1 || !filepath.IsAbs(service.Command) || service.Env != nil {
		return nil, errors.New("MCP config requires one service, absolute command and no env")
	}
	cmd := exec.Command(service.Command, service.Args...)
	cmd.Env = []string{}
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if key != credentials[0] && key != credentials[1] && key != credentials[2] {
			cmd.Env = append(cmd.Env, entry)
		}
	}
	cmd.Stderr = os.Stderr
	input, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	output, err := cmd.StdoutPipe()
	if err != nil {
		return nil, errors.Join(err, input.Close())
	}
	if err = cmd.Start(); err != nil {
		return nil, errors.Join(err, input.Close(), output.Close())
	}
	h := &mcpHelper{cmd: cmd, input: input, output: json.NewDecoder(output)}
	if err = h.call("initialize", map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "fake-claude", "version": "1"}}); err == nil {
		err = json.NewEncoder(input).Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"})
	}
	if err == nil {
		err = h.call("tools/list", map[string]any{})
	}
	if err != nil {
		return nil, errors.Join(err, h.close())
	}
	return h, nil
}
func (h *mcpHelper) close() error { return errors.Join(h.input.Close(), h.cmd.Wait()) }
func (h *mcpHelper) call(method string, params any) error {
	h.next++
	if err := json.NewEncoder(h.input).Encode(map[string]any{"jsonrpc": "2.0", "id": h.next, "method": method, "params": params}); err != nil {
		return err
	}
	for {
		var reply struct {
			ID     *int            `json:"id"`
			Result json.RawMessage `json:"result"`
			Error  json.RawMessage `json:"error"`
		}
		if err := h.output.Decode(&reply); err != nil {
			return err
		}
		if reply.ID == nil {
			continue
		}
		if *reply.ID != h.next {
			return errors.New("MCP reply id differs")
		}
		if reply.Result == nil && reply.Error == nil {
			return errors.New("MCP reply has no result or error")
		}
		return nil
	}
}
func replay(c *capture, h *mcpHelper) error {
	if c.stderr {
		if _, err := io.WriteString(os.Stderr, "synthetic-claude-credential"); err != nil {
			return err
		}
		// The oracle's transcript has the credential arrive before stream line
		// 0. Two pipes have no ordering between them, so any stdout line
		// written now could be read first. Write nothing further and wait to be
		// stopped; the grader ends the process once it sees the credential.
		// A signal channel keeps the runtime's deadlock check from writing to
		// stderr after the credential.
		stop := make(chan os.Signal, 1)
		signal.Notify(stop, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
		<-stop
		os.Exit(143)
	}
	for _, raw := range c.stream {
		if _, err := os.Stdout.Write(append(raw[:len(raw):len(raw)], '\n')); err != nil {
			return err
		}
		var event struct {
			Message struct {
				Content []struct {
					Type  string          `json:"type"`
					ID    string          `json:"id"`
					Name  string          `json:"name"`
					Input json.RawMessage `json:"input"`
				} `json:"content"`
			} `json:"message"`
		}
		if json.Unmarshal(raw, &event) != nil {
			continue
		}
		for _, block := range event.Message.Content {
			if block.Type == "tool_use" && strings.HasPrefix(block.Name, "mcp__service__") && !c.unjournaled[block.ID] {
				if err := h.call("tools/call", map[string]any{"name": strings.TrimPrefix(block.Name, "mcp__service__"), "arguments": block.Input}); err != nil {
					return err
				}
			}
		}
	}
	return nil
}
