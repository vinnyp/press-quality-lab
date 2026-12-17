// A native, offline control-protocol peer for the compatibility test.
package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"syscall"
)

type behavior struct {
	Reply, Field          string
	Value                 any
	IgnoreTerm, Never     bool
	Stderr, Mark, Counter string
}

func main() {
	if err := run(); err != nil {
		os.Exit(1)
	}
}
func run() error {
	if len(os.Args) == 2 && os.Args[1] == "--version" {
		_, err := fmt.Println("0.0.0 (Claude Code)")
		return err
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
	helper := exec.Command(s.Command, s.Args...)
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
	go func() { _ = helper.Wait(); close(dead) }()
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
		if b.Never {
			continue
		}
		var body map[string]any
		switch request.Request.Subtype {
		case "initialize":
			body = map[string]any{"commands": []any{map[string]any{"builtin": true}}, "output_style": "default", "current_permission_mode": "default", "models": []any{map[string]any{"resolvedModel": "claude-sonnet-5-5"}}}
		case "mcp_status":
			status := "connected"
			select {
			case <-dead:
				status = "failed"
			default:
			}
			body = map[string]any{"mcpServers": []any{map[string]any{"name": "service", "status": status, "tools": tools}}}
		case "get_context_usage":
			instructions := []any{}
			if initialization["instructions"] != nil {
				instructions = append(instructions, map[string]any{"serverName": "service"})
			}
			body = map[string]any{"toolSearch": map[string]any{"enabled": false}, "mcpTools": mcpTools, "tools": []any{}, "categories": []any{map[string]any{"id": "mcp_tools", "tokens": len(mcpTools) * 100}}, "agents": []any{}, "memoryFiles": []any{}, "mcpInstructions": instructions}
		default:
			return fmt.Errorf("unknown control")
		}
		if b.Reply == request.Request.Subtype {
			body[b.Field] = b.Value
		}
		if err = writer.Encode(map[string]any{"type": "control_response", "response": map[string]any{"subtype": "success", "request_id": request.RequestID, "response": body}}); err != nil {
			return err
		}
	}
	return scanner.Err()
}
