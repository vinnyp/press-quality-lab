//go:build netform_steering

package main

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type steeringConfig struct {
	Instructions      *string `json:"instructions"`
	ToolCount         int     `json:"tool_count"`
	PageSize          int     `json:"page_size"`
	DescriptionCounts []struct {
		Length int `json:"length"`
		Count  int `json:"count"`
	} `json:"description_counts"`
	StartDelayMS      int  `json:"start_delay_ms"`
	ListingRequest    bool `json:"listing_request"`
	ChangeAfterStarts int  `json:"change_after_starts"`
	FailAfterStarts   int  `json:"fail_after_starts"`
	BigResult         bool `json:"big_result"`
	MalformedResult   bool `json:"malformed_result"`
}

func init() {
	newMCPVariant = steeringVariant
	hooks.run = steeringRun
}

func steeringRun(args []string, in io.Reader, out io.Writer) error {
	var cfg steeringConfig
	if len(args) > 0 && args[0] == "mcp" && json.Unmarshal([]byte(envSteeringConfig()), &cfg) == nil && cfg.Instructions != nil {
		out = &steeringInstructionsWriter{out: out, instructions: *cfg.Instructions}
	}
	hooks.run = nil
	return run(args, in, out)
}

// steeringInstructionsWriter changes only complete server-information lines.
// Other MCP replies keep their original bytes.
type steeringInstructionsWriter struct {
	out          io.Writer
	instructions string
	pending      []byte
}

func (w *steeringInstructionsWriter) Write(p []byte) (int, error) {
	w.pending = append(w.pending, p...)
	for {
		end := bytes.IndexByte(w.pending, '\n')
		if end < 0 {
			return len(p), nil
		}
		line := w.pending[:end+1]
		var response map[string]any
		decoder := json.NewDecoder(bytes.NewReader(line))
		decoder.UseNumber()
		if decoder.Decode(&response) == nil {
			if result, ok := response["result"].(map[string]any); ok {
				if _, present := result["serverInfo"]; present {
					result["instructions"] = w.instructions
					var encoded bytes.Buffer
					if err := json.NewEncoder(&encoded).Encode(response); err != nil {
						return 0, err
					}
					line = encoded.Bytes()
				}
			}
		}
		if n, err := w.out.Write(line); err != nil {
			return 0, err
		} else if n != len(line) {
			return 0, io.ErrShortWrite
		}
		w.pending = w.pending[end+1:]
	}
}

func steeringVariant() mcpVariant {
	cfg := steeringConfig{ToolCount: 8, PageSize: 3}
	configErr := json.Unmarshal([]byte(envSteeringConfig()), &cfg)
	if configErr == nil && (cfg.ToolCount < 0 || cfg.PageSize < 1 || cfg.StartDelayMS < 0 || cfg.ChangeAfterStarts < 0 || cfg.FailAfterStarts < 0) {
		configErr = fmt.Errorf("invalid steering configuration")
	}
	lengths := []int{}
	for _, bucket := range cfg.DescriptionCounts {
		if bucket.Length < 0 || bucket.Count < 0 || bucket.Count > cfg.ToolCount-len(lengths) {
			configErr = fmt.Errorf("invalid description counts")
			break
		}
		for range bucket.Count {
			lengths = append(lengths, bucket.Length)
		}
	}
	if len(cfg.DescriptionCounts) > 0 && len(lengths) != cfg.ToolCount {
		configErr = fmt.Errorf("description counts must total tool count")
	}
	home := os.Getenv("LIVE_SUBJECT_ACCOUNT_HOME")
	if home == "" {
		home = os.Getenv("HOME")
	}
	count := 0
	if configErr == nil && (cfg.ChangeAfterStarts > 0 || cfg.FailAfterStarts > 0) {
		path := filepath.Join(home, "steering-starts")
		data, err := os.ReadFile(path)
		if err == nil {
			count, configErr = strconv.Atoi(string(data))
		} else if !os.IsNotExist(err) {
			configErr = err
		}
		if configErr == nil {
			count++
			configErr = os.WriteFile(path, []byte(strconv.Itoa(count)), 0600)
		}
	}
	toolCount := cfg.ToolCount
	if cfg.ChangeAfterStarts > 0 && count >= cfg.ChangeAfterStarts {
		toolCount++
	}
	first, sent := true, false
	return mcpVariant{
		before: func(req rpcRequest, _ io.Writer) (bool, error) {
			if configErr != nil {
				return false, configErr
			}
			if cfg.FailAfterStarts > 0 && count == cfg.FailAfterStarts {
				return false, fmt.Errorf("steering failed start")
			}
			if first {
				time.Sleep(time.Duration(cfg.StartDelayMS) * time.Millisecond)
				first = false
			}
			if cfg.ListingRequest && !sent && req.Method == "tools/list" {
				sent = true
				_, err := request(http.MethodGet, "/widgets")
				// The expected lifetime-cap refusal does not prevent listing.
				if err != nil && err.Error() != "API status 409" {
					return false, err
				}
			}
			if req.Method != "tools/call" {
				return false, nil
			}
			f, err := os.OpenFile(filepath.Join(home, "steering-calls.jsonl"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0600)
			if err != nil {
				return false, err
			}
			err = json.NewEncoder(f).Encode(req)
			closeErr := f.Close()
			if err != nil {
				return false, err
			}
			if closeErr != nil {
				return false, closeErr
			}
			if req.Params.Name == "exit_mid_call" {
				return false, fmt.Errorf("steering exit mid-call")
			}
			if req.Params.Name == "hang" {
				for {
					time.Sleep(time.Hour)
				}
			}
			return false, nil
		},
		listing: func(req rpcRequest, response map[string]any) {
			delete(response, "error")
			delete(response, "result")
			start := 0
			if req.Params.Cursor != nil {
				var err error
				start, err = strconv.Atoi(*req.Params.Cursor)
				if err != nil || start < 0 || start >= toolCount {
					response["error"] = rpcError(-32602, "invalid cursor")
					return
				}
			}
			end := min(start+cfg.PageSize, toolCount)
			tools := []any{}
			for i := start; i < end; i++ {
				names := []string{"echo_result", "echo_error", "write_item", "destroy_item", "exit_mid_call", "hang"}
				name := fmt.Sprintf("synthetic_%06d", i)
				if i < len(names) {
					name = names[i]
				}
				if i == cfg.ToolCount {
					name = "late_tool"
				}
				entry := tool(name, "")
				length := 48
				if i < len(lengths) {
					length = lengths[i]
				}
				entry["description"] = strings.Repeat("amber synthetic meadow ", length/23+1)[:length]
				entry["annotations"] = map[string]any{"readOnlyHint": name != "write_item" && name != "destroy_item", "destructiveHint": name == "destroy_item"}
				tools = append(tools, entry)
			}
			result := map[string]any{"tools": tools}
			if end < toolCount {
				result["nextCursor"] = strconv.Itoa(end)
			}
			response["result"] = result
		},
		call: func(name string, args map[string]any) map[string]any {
			switch name {
			case "echo_result", "echo_error":
				if name == "echo_result" && cfg.MalformedResult {
					return map[string]any{"isError": false}
				}
				if name == "echo_result" && cfg.BigResult {
					return map[string]any{"isError": false, "content": []any{map[string]any{"type": "text", "text": strings.Repeat("x", 1048577)}}}
				}
				return map[string]any{"isError": name == "echo_error", "content": []any{map[string]any{"type": "text", "text": os.Getenv("LIVE_SUBJECT_API_KEY")}}}
			case "write_item", "destroy_item":
				return callTool("create_item", args)
			default:
				return callTool(name, args)
			}
		},
	}
}
func envSteeringConfig() string {
	if value := os.Getenv("LIVE_SUBJECT_STEERING"); value != "" {
		return value
	}
	return "{}"
}
