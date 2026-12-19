package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// Each original line stays byte-for-byte intact until an edit touches it.
type capture struct {
	controls     []control
	stream       [][]byte
	unjournaled  map[string]bool
	stderr       bool
	secondHelper bool
}

type object = map[string]any

func decodeObject(data []byte) (object, error) {
	var value object
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.UseNumber()
	err := dec.Decode(&value)
	return value, err
}
func cloneObject(value object) object {
	result := object{}
	for key, field := range value {
		result[key] = field
	}
	return result
}
func content(value object) []any {
	message, ok := value["message"].(object)
	if !ok {
		return nil
	}
	blocks, ok := message["content"].([]any)
	if !ok {
		return nil
	}
	return blocks
}
func knownEdit(name string) bool {
	switch name {
	case "extra_server", "nonbuiltin_command", "output_style", "control_permission_mode", "extra_mcp_tool", "missing_mcp_tool", "builtin_tools", "unknown_category", "context_agents", "foreign_instructions", "unexpected_instructions", "credential_control", "not_connected", "tool_mismatch", "tool_search", "deferred_tools", "token_sum", "extension", "model_absent", "newer_version", "second_helper", "credential_result", "credential_stderr", "tool_uses", "stream_overflow", "unjournaled_tool_use", "unjournaled_error", "unjournaled_unsent", "identical_rejected_first", "permission_denial", "double_upstream", "error_over_limit", "echoed_session", "lifetime_token":
		return true
	}
	return false
}
func loadCapture(dir string, edits []string) (*capture, error) {
	c := &capture{unjournaled: map[string]bool{}}
	data, err := os.ReadFile(filepath.Join(dir, "control.jsonl"))
	if err != nil {
		return nil, err
	}
	lines := scanner(bytes.NewReader(data))
	for lines.Scan() {
		var reply control
		if err = json.Unmarshal(lines.Bytes(), &reply); err != nil {
			return nil, err
		}
		c.controls = append(c.controls, reply)
	}
	if err = lines.Err(); err != nil {
		return nil, err
	}
	data, err = os.ReadFile(filepath.Join(dir, "stream.jsonl"))
	if err != nil {
		return nil, err
	}
	for _, line := range bytes.Split(bytes.TrimSuffix(data, []byte("\n")), []byte("\n")) {
		if len(line) > 0 {
			c.stream = append(c.stream, line)
		}
	}
	for _, name := range edits {
		if err = c.edit(name); err != nil {
			return nil, fmt.Errorf("edit %s: %w", name, err)
		}
	}
	return c, nil
}
func (c *capture) edit(name string) error {
	// Status polling is replayed unchanged before the final status report.
	replies := map[string]int{}
	for i, reply := range c.controls {
		replies[reply.Request] = i
	}
	subtype := ""
	switch name {
	case "extra_server", "not_connected", "tool_mismatch":
		subtype = "mcp_status"
	case "nonbuiltin_command", "output_style", "control_permission_mode", "credential_control", "model_absent":
		subtype = "initialize"
	case "extra_mcp_tool", "missing_mcp_tool", "builtin_tools", "unknown_category", "context_agents", "foreign_instructions", "unexpected_instructions", "tool_search", "deferred_tools", "token_sum", "extension":
		subtype = "get_context_usage"
	}
	if subtype != "" {
		index, ok := replies[subtype]
		if !ok {
			return fmt.Errorf("missing %s reply", subtype)
		}
		reply := &c.controls[index]
		body, err := decodeObject(reply.Response.Response["response"])
		if err != nil {
			return err
		}
		switch name {
		case "extra_server":
			servers := captureValue[[]any](body["mcpServers"])
			body["mcpServers"] = append(servers, cloneObject(captureValue[object](servers[0])))
		case "not_connected":
			captureValue[object](captureValue[[]any](body["mcpServers"])[0])["status"] = "pending"
		case "tool_mismatch":
			server := captureValue[object](captureValue[[]any](body["mcpServers"])[0])
			tools := captureValue[[]any](server["tools"])
			server["tools"] = tools[:len(tools)-1]
		case "nonbuiltin_command":
			captureValue[object](captureValue[[]any](body["commands"])[0])["builtin"] = false
		case "output_style":
			body["output_style"] = "custom"
		case "control_permission_mode":
			body["current_permission_mode"] = "dontAsk"
		case "credential_control":
			body["credential"] = "synthetic-claude-credential"
		case "model_absent":
			body["models"] = []any{}
		case "extra_mcp_tool":
			tools := captureValue[[]any](body["mcpTools"])
			extra := cloneObject(captureValue[object](tools[0]))
			extra["name"] = "mcp__service__not_served"
			extra["tokens"] = 0
			body["mcpTools"] = append(tools, extra)
		case "missing_mcp_tool":
			body["mcpTools"] = captureValue[[]any](body["mcpTools"])[1:]
		case "builtin_tools":
			body["tools"] = []any{object{"name": "Read"}}
		case "unknown_category":
			body["categories"] = append(captureValue[[]any](body["categories"]), object{"id": "other", "tokens": 0})
		case "context_agents":
			body["agents"] = []any{object{"name": "synthetic-agent"}}
		case "foreign_instructions":
			body["mcpInstructions"] = []any{object{"serverName": "other"}}
		case "unexpected_instructions":
			body["mcpInstructions"] = []any{object{"serverName": "service"}}
		case "tool_search":
			captureValue[object](body["toolSearch"])["enabled"] = true
		case "deferred_tools", "token_sum":
			tokens := int64(1)
			if name == "token_sum" {
				var sum int64
				for _, tool := range captureValue[[]any](body["mcpTools"]) {
					n, err := captureValue[json.Number](captureValue[object](tool)["tokens"]).Int64()
					if err != nil {
						return err
					}
					sum += n
				}
				tokens = (95*sum+99)/100 - 1
			}
			for _, category := range captureValue[[]any](body["categories"]) {
				if captureValue[object](category)["id"] == "mcp_tools" {
					captureValue[object](category)["tokens"] = tokens
				}
			}
		case "extension":
			body["memoryFiles"] = append(captureValue[[]any](body["memoryFiles"]), object{"path": "/synthetic/instruction"})
		}
		data, err := json.Marshal(body)
		if err != nil {
			return err
		}
		reply.Response.Response["response"] = data
		return nil
	}
	switch name {
	case "newer_version", "double_upstream":
		return nil // Version and subject-side traffic are handled outside the stream.
	case "second_helper":
		c.secondHelper = true
		return nil
	case "credential_stderr":
		c.stderr = true
		return nil
	case "stream_overflow":
		data, err := json.Marshal(object{"type": "system", "padding": strings.Repeat("x", 64<<20)})
		if err != nil {
			return err
		}
		c.stream = [][]byte{data}
		return nil
	}
	for index, raw := range c.stream {
		value, err := decodeObject(raw)
		if err != nil {
			continue
		} // Some captures deliberately contain invalid stream lines.
		changed := false
		blocks := content(value)
		switch name {
		case "credential_result", "lifetime_token", "error_over_limit":
			for _, item := range blocks {
				block := captureValue[object](item)
				if block["type"] != "tool_result" {
					continue
				}
				switch name {
				case "credential_result":
					block["content"] = "synthetic-claude-credential"
				case "lifetime_token":
					block["content"] = []any{object{"type": "text", "text": "synthetic-issued-session"}}
				case "error_over_limit":
					block["content"] = []any{object{"type": "text", "text": "The tool's result was too large to return."}}
					block["is_error"] = true
				}
				changed = true
				if name == "credential_result" {
					break
				}
			}
		case "permission_denial":
			if value["type"] == "result" {
				value["permission_denials"] = []any{object{"tool_name": "mcp__service__echo_result"}}
				changed = true
			}
		case "echoed_session":
			for _, item := range blocks {
				block := captureValue[object](item)
				if block["type"] == "tool_use" && block["name"] == "mcp__service__echo_result" {
					block["input"] = object{"token": "synthetic-issued-session"}
					changed = true
				}
			}
		case "tool_uses", "unjournaled_tool_use", "unjournaled_error", "unjournaled_unsent", "identical_rejected_first":
			if value["type"] != "assistant" {
				continue
			}
			for _, item := range blocks {
				block := captureValue[object](item)
				if block["type"] != "tool_use" {
					continue
				}
				if name == "tool_uses" {
					generated := make([]any, 4097)
					for i := range generated {
						extra := cloneObject(block)
						extra["id"] = fmt.Sprintf("toolu_generated_%d", i)
						generated[i] = extra
					}
					captureValue[object](value["message"])["content"] = generated
					data, err := json.Marshal(value)
					if err != nil {
						return err
					}
					c.stream = [][]byte{data}
					return nil
				}
				extra := cloneObject(block)
				suffix := "_extra"
				if name == "identical_rejected_first" {
					suffix = "_rejected"
				}
				id := captureValue[string](block["id"]) + suffix
				extra["id"] = id
				c.unjournaled[id] = true
				if name == "identical_rejected_first" {
					blocks = append([]any{extra}, blocks...)
				} else {
					blocks = append(blocks, extra)
				}
				captureValue[object](value["message"])["content"] = blocks
				data, err := json.Marshal(value)
				if err != nil {
					return err
				}
				c.stream[index] = data
				if name != "unjournaled_unsent" {
					result, err := json.Marshal(object{"type": "user", "message": object{"content": []any{object{"type": "tool_result", "tool_use_id": id, "is_error": name != "unjournaled_tool_use", "content": []any{}}}}})
					if err != nil {
						return err
					}
					tail := append([][]byte{result}, c.stream[index+1:]...)
					c.stream = append(c.stream[:index+1], tail...)
				}
				return nil
			}
		}
		if changed {
			data, err := json.Marshal(value)
			if err != nil {
				return err
			}
			c.stream[index] = data
			if name == "credential_result" {
				return nil
			}
		}
	}
	return nil
}

// Edit inputs are the sealed captures, whose field types are fixed.
func captureValue[T any](value any) T {
	result, ok := value.(T)
	if !ok {
		panic(fmt.Sprintf("unexpected capture field type %T", value))
	}
	return result
}
