// A native, offline control-protocol peer for the compatibility test.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
)

type behavior struct {
	ReconnectAt, RefusedHello, ChildMark                              string
	Detached                                                          bool
	RefusedBefore                                                     bool
	DeliveredSettings, TokenStderr                                    bool
	SocketMark                                                        string
	ExtraHelper, Stray                                                bool
	TokenOutput, StdoutCredential, CredentialAfterNoise, ControlNoise bool
	Statuses                                                          []string
	Restart, SeparateGroup                                            bool
	Noise                                                             int
	ExitAfter                                                         string
	PostStatus                                                        string
	Reply, Field                                                      string
	Value                                                             any
	IgnoreTerm, Never                                                 bool
	StartMark                                                         string
	StatusMark                                                        string
	Stderr, Mark, Counter                                             string
}

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) > 1 && (os.Args[1] == "__pql_gateway" || os.Args[1] == "__compat_wait") {
		time.Sleep(10 * time.Second)
		return nil
	}

	executable, err := os.Executable()
	if err != nil {
		return err
	}
	raw, err := os.ReadFile(filepath.Join(filepath.Dir(executable), "behavior.json"))
	if err != nil {
		return err
	}
	var b behavior
	if err = json.Unmarshal(raw, &b); err != nil {
		return err
	}
	if b.StartMark != "" {
		if err = os.WriteFile(b.StartMark, []byte("started"), 0600); err != nil {
			return err
		}
	}
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, err := fmt.Println("0.0.0 (Claude Code)")
		return err
	}
	if b.DeliveredSettings {
		directory := filepath.Join(os.Getenv("CLAUDE_CONFIG_DIR"), "nested")
		if err = os.MkdirAll(directory, 0700); err != nil {
			return err
		}
		for name, body := range map[string]string{"remote-settings.json": `{"Allowed":{"Child":"private_setting_value"},"bad-key":"private_setting_value"}`, "policy-limits.json": `[]`} {
			if err = os.WriteFile(filepath.Join(directory, name), []byte(body), 0600); err != nil {
				return err
			}
		}
	}
	if b.IgnoreTerm {
		signal.Ignore(syscall.SIGTERM)
	}
	if b.Mark != "" {
		value := []byte("started")
		if b.Counter != "" {
			value, err = os.ReadFile(b.Counter)
			if err != nil {
				return err
			}
		}
		if err = os.WriteFile(b.Mark, value, 0600); err != nil {
			return err
		}
	}
	if b.Stderr != "" {
		if _, err = fmt.Fprintln(os.Stderr, b.Stderr); err != nil {
			return err
		}
	}
	var configPath string
	for i, arg := range os.Args {
		if arg == "--mcp-config" && i+1 < len(os.Args) {
			configPath = os.Args[i+1]
		}
	}
	raw, err = os.ReadFile(configPath)
	if err != nil {
		return err
	}
	var config struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if err = json.Unmarshal(raw, &config); err != nil {
		return err
	}
	s := config.Servers["service"]
	if b.SocketMark != "" {
		for i, arg := range s.Args {
			if arg == "--socket" && i+1 < len(s.Args) {
				if err = os.WriteFile(b.SocketMark, []byte(s.Args[i+1]), 0600); err != nil {
					return err
				}
			}
		}
	}
	if b.ExtraHelper || b.Stray {
		mode := "__pql_gateway"
		if b.Stray {
			mode = "__compat_wait"
		}
		socket := ""
		for i, arg := range s.Args {
			if arg == "--socket" && i+1 < len(s.Args) {
				socket = s.Args[i+1]
			}
		}
		extra := exec.Command(executable, mode, "--socket", socket)
		extra.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err = extra.Start(); err != nil {
			return err
		}
		go func() { _ = extra.Wait() }()
	}
	if b.Detached {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		extra := exec.Command(executable, "__compat_wait", filepath.Dir(cwd))
		extra.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		if err = extra.Start(); err != nil {
			return err
		}
		go func() { _ = extra.Wait() }()
		if err = os.WriteFile(b.ChildMark, []byte(fmt.Sprint(extra.Process.Pid)), 0600); err != nil {
			return err
		}
	}
	if b.TokenStderr {
		for i, arg := range s.Args {
			if arg == "--token" && i+1 < len(s.Args) {
				if _, err = fmt.Fprintln(os.Stderr, s.Args[i+1]); err != nil {
					return err
				}
			}
		}
	}
	if b.TokenOutput {
		for i, arg := range s.Args {
			if arg == "--token" && i+1 < len(s.Args) {
				if _, err = fmt.Fprintln(os.Stdout, s.Args[i+1]); err != nil {
					return err
				}
			}
		}
	}
	if b.StdoutCredential {
		if _, err = fmt.Fprintln(os.Stdout, os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")); err != nil {
			return err
		}
	}
	helper := exec.Command(s.Command, s.Args...)
	if b.SeparateGroup {
		helper.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
	}
	helper.Env = []string{"PATH=/usr/bin:/bin:/usr/sbin:/sbin"}
	input, err := helper.StdinPipe()
	if err != nil {
		return err
	}
	output, err := helper.StdoutPipe()
	if err != nil {
		return err
	}
	helper.Stderr = io.Discard
	if err = helper.Start(); err != nil {
		return err
	}
	dead := make(chan struct{})
	go func() {
		_ = helper.Wait()
		close(dead)
		if b.Restart {
			replacement := exec.Command(s.Command, s.Args...)
			replacement.Env = []string{"PATH=/usr/bin:/bin"}
			if replacement.Start() == nil {
				_ = replacement.Wait()
			}
		}
	}()
	defer func() { _ = input.Close(); _ = helper.Process.Kill(); <-dead }()
	enc, dec := json.NewEncoder(input), json.NewDecoder(output)
	call := func(id int, method string) (map[string]any, error) {
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{}, "clientInfo": map[string]string{"name": "standin", "version": "1"}}}); err != nil {
			return nil, err
		}
		var response struct{ Result map[string]any }
		err := dec.Decode(&response)
		return response.Result, err
	}
	initialization, err := call(1, "initialize")
	if err != nil {
		return err
	}
	if err = enc.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/initialized"}); err != nil {
		return err
	}
	listing, err := call(2, "tools/list")
	if err != nil {
		return err
	}
	listed, ok := listing["tools"].([]any)
	if !ok {
		return fmt.Errorf("no tools")
	}
	tools, mcpTools := []any{}, []any{}
	for _, v := range listed {
		tool, ok := v.(map[string]any)
		if !ok {
			return fmt.Errorf("bad tool")
		}
		name, ok := tool["name"].(string)
		if !ok {
			return fmt.Errorf("bad name")
		}
		tools = append(tools, map[string]any{"name": name})
		mcpTools = append(mcpTools, map[string]any{"name": "mcp__service__" + name, "serverName": "service", "tokens": 100})
	}
	reconnect := func() {
		args := append([]string(nil), s.Args...)
		if b.RefusedHello != "" {
			values := map[string]string{}
			for i := 0; i+1 < len(args); i++ {
				values[args[i]] = args[i+1]
			}
			hello := gatewaywire.Hello{Token: values["--token"], BuildID: values["--build"], Version: 1}
			if b.RefusedHello == "token" {
				hello.Token = "wrong"
			} else {
				hello.BuildID = "wrong"
			}
			conn, err := net.Dial("unix", values["--socket"])
			if err != nil {
				return
			}
			defer func() { _ = conn.Close() }()
			_ = conn.SetDeadline(time.Now().Add(time.Second))
			_ = gatewaywire.WriteHello(conn, hello, 2097152)
			_, _ = io.Copy(io.Discard, conn)
			return
		}
		replacement := exec.Command(s.Command, args...)
		replacement.Env = []string{"PATH=/usr/bin:/bin"}
		_ = replacement.Run()
	}
	if b.ReconnectAt == "term" {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		go func() { <-signals; reconnect(); os.Exit(0) }()
	}
	statusCalls := 0
	scanner := bufio.NewScanner(os.Stdin)
	writer := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var request struct {
			Type, RequestID string
			Request         struct{ Subtype string }
		}
		var wire struct {
			Type    string `json:"type"`
			ID      string `json:"request_id"`
			Request struct {
				Subtype string `json:"subtype"`
			} `json:"request"`
		}
		if err = json.Unmarshal(scanner.Bytes(), &wire); err != nil {
			return err
		}
		request.Type = wire.Type
		request.RequestID = wire.ID
		request.Request.Subtype = wire.Request.Subtype
		if request.Type != "control_request" {
			return fmt.Errorf("non control input")
		}
		if request.Request.Subtype == "initialize" && b.ReconnectAt == "before" {
			reconnect()
		}
		if b.Never {
			continue
		}
		var body map[string]any
		switch request.Request.Subtype {
		case "initialize":
			body = map[string]any{"commands": []any{map[string]any{"builtin": true}}, "output_style": "default", "current_permission_mode": "default", "models": []any{map[string]any{"resolvedModel": "claude-sonnet-5-5"}}}
		case "mcp_status":
			status := "connected"
			statusCalls++
			if b.StatusMark != "" {
				if err = os.WriteFile(b.StatusMark, []byte(fmt.Sprint(statusCalls)), 0600); err != nil {
					return err
				}
			}

			select {
			case <-dead:
				status = "failed"
			default:
			}
			if len(b.Statuses) > 0 {
				i := statusCalls - 1
				if i >= len(b.Statuses) {
					i = len(b.Statuses) - 1
				}
				status = b.Statuses[i]
			}
			if statusCalls > 1 && b.PostStatus != "" {
				status = b.PostStatus
			}
			body = map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": status, "tools": tools, "config": map[string]any{"type": "stdio", "command": s.Command, "args": s.Args}}}}
			if status == "" {
				body["mcpServers"] = []any{}
			}
		case "get_context_usage":
			instructions := []any{}
			if initialization["instructions"] != nil {
				instructions = append(instructions, map[string]any{"serverName": "service"})
			}
			body = map[string]any{"toolSearch": map[string]any{"enabled": false}, "mcpTools": mcpTools, "tools": []any{}, "categories": []any{map[string]any{"id": "mcp_tools", "tokens": len(mcpTools) * 100}}, "agents": []any{}, "memoryFiles": []any{}, "mcpInstructions": instructions}
		default:
			return fmt.Errorf("unknown control")
		}
		if b.ExitAfter == request.Request.Subtype {
			return nil
		}
		if b.Reply == request.Request.Subtype {
			body[b.Field] = b.Value
		}
		if request.Request.Subtype == "get_context_usage" && b.Noise > 0 {
			if _, err = fmt.Fprint(os.Stderr, strings.Repeat("x\n", b.Noise/2)); err != nil {
				return err
			}
			if b.CredentialAfterNoise {
				if _, err = fmt.Fprintln(os.Stderr, os.Getenv("CLAUDE_CODE_OAUTH_TOKEN")); err != nil {
					return err
				}
			}
			if _, err = fmt.Fprint(os.Stdout, strings.Repeat("notice\n", 100)); err != nil {
				return err
			}
		}
		if request.Request.Subtype == "get_context_usage" && b.RefusedBefore {
			for i, arg := range s.Args {
				if arg == "--socket" && i+1 < len(s.Args) {
					conn, dialErr := net.DialUnix("unix", nil, &net.UnixAddr{Name: s.Args[i+1], Net: "unix"})
					if dialErr != nil {
						return dialErr
					}
					if err = conn.CloseWrite(); err != nil {
						return err
					}
					if _, err = io.Copy(io.Discard, conn); err != nil {
						return err
					}
					if err = conn.Close(); err != nil {
						return err
					}
				}
			}
		}
		if err = writer.Encode(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": request.RequestID, "response": body}}); err != nil {
			return err
		}
		if request.Request.Subtype == "get_context_usage" && b.ControlNoise {
			for i := 0; i < 100; i++ {
				if err = writer.Encode(map[string]any{"type": "control_response", "response": map[string]any{"request_id": "unrequested"}}); err != nil {
					return err
				}
			}
		}

	}
	if b.ReconnectAt == "close_input" {
		reconnect()
	}
	return scanner.Err()
}
