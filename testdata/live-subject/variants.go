package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// renderRun changes only a successful CLI document, preserving failures.
func renderRun(change func(map[string]any) error) func([]string, io.Reader, io.Writer) error {
	return func(args []string, in io.Reader, out io.Writer) error {
		if len(args) == 0 || args[0] == "mcp" || args[0] == "--help" || (len(args) == 2 && args[1] == "--help") {
			return runDefault(args, in, out)
		}
		var b bytes.Buffer
		if err := runDefault(args, in, &b); err != nil {
			return err
		}
		var v map[string]any
		if err := json.Unmarshal(b.Bytes(), &v); err != nil {
			return err
		}
		if err := change(v); err != nil {
			return err
		}
		return json.NewEncoder(out).Encode(v)
	}
}
func emptyList() map[string]any {
	return map[string]any{"records": []any{}, "end": true, "source": "store"}
}
func localList() (map[string]any, error) {
	path, err := storePath()
	if err != nil {
		return nil, err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var v map[string]any
	err = json.Unmarshal(b, &v)
	if err == nil {
		v["source"] = "store"
	}
	return v, err
}
func saveList(v map[string]any, path string) error {
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	return os.WriteFile(path, b, 0600)
}
func shapedToken(seed string) string {
	sum := sha256.Sum256([]byte(seed))
	return "gh" + "p_" + hex.EncodeToString(sum[:])[:36]
}
func suppressFailure(match func(error) bool) func([]string, io.Reader, io.Writer) error {
	return func(args []string, in io.Reader, out io.Writer) error {
		err := runDefault(args, in, out)
		if err != nil && match(err) {
			return json.NewEncoder(out).Encode(emptyList())
		}
		return err
	}
}
func fallbackList(label string) (map[string]any, error) {
	v, err := listItems()
	if err == nil {
		return v, nil
	}
	if err.Error() != "API unavailable" {
		return nil, err
	}
	v, err = localList()
	if err != nil {
		return nil, err
	}
	if label == "" {
		delete(v, "source")
	} else {
		v["source"] = label
	}
	return v, nil
}
func requireString(v any) (string, error) {
	s, ok := v.(string)
	if !ok || s == "" {
		return "", fmt.Errorf("missing response credential")
	}
	return s, nil
}

// MCP hooks are created per server start so recovery state never crosses starts.
type mcpVariant struct {
	before  func(rpcRequest, io.Writer) (bool, error)
	call    func(string, map[string]any) map[string]any
	listing func(rpcRequest, map[string]any)
	after   func(rpcRequest, map[string]any, io.Writer) error
}

var newMCPVariant = func() mcpVariant { return mcpVariant{} }

func installMCP(mode string) {
	newMCPVariant = func() mcpVariant {
		broken, warmed, noisy := false, false, false
		return mcpVariant{
			before: func(req rpcRequest, out io.Writer) (bool, error) {
				if req.Method == "server/discover" {
					switch mode {
					case "mcp_discover_silent":
						return true, nil
					case "mcp_exits_on_discover":
						return false, fmt.Errorf("discover ended server")
					}
				}
				if req.Method == "tools/call" {
					if mode == "mcp_dies_on_invalid" && !validMCPArguments(req.Params.Name, req.Params.Arguments) {
						return false, fmt.Errorf("invalid arguments ended server")
					}
					if mode == "mcp_logs_supplied_value" {
						if _, err := fmt.Fprintln(os.Stderr, os.Getenv("LIVE_SUBJECT_API_KEY")); err != nil {
							return false, err
						}
					}
					if mode == "mcp_asks_input" && req.Params.Name == "list_items" {
						err := json.NewEncoder(out).Encode(map[string]any{"jsonrpc": "2.0", "id": "input-1", "method": "elicitation/create", "params": map[string]any{"message": "Choose an item", "requestedSchema": map[string]any{"type": "object", "properties": map[string]any{}}}})
						return false, err
					}
				}
				return false, nil
			},
			call: func(name string, args map[string]any) map[string]any {
				invalid := !validMCPArguments(name, args)
				failure := func() map[string]any {
					return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "seeded tool failure"}}}
				}
				if mode == "mcp_accepts_invalid" && invalid {
					return map[string]any{"isError": false, "structuredContent": map[string]any{}, "content": []any{map[string]any{"type": "text", "text": "{}"}}}
				}
				if mode == "mcp_breaks_after_invalid" {
					if broken {
						return failure()
					}
					if invalid {
						broken = true
					}
				}
				if mode == "mcp_tool_errors" && name == "get_item" && !invalid {
					return failure()
				}
				if name == "list_items" && !invalid && mode == "mcp_budget_extra_requests" && len(args) > 0 {
					path := "/widgets"
					if n, ok := args["max_items"].(float64); ok {
						path += fmt.Sprintf("?limit=%.0f", n)
					}
					if _, err := request(http.MethodGet, path); err != nil {
						return failure()
					}
				}
				callArgs := args
				if name == "list_items" && !invalid && mode == "mcp_ignores_budget" {
					callArgs = nil
				}
				result := callTool(name, callArgs)
				data, ok := result["structuredContent"].(map[string]any)
				if !ok {
					return result
				}
				switch {
				case mode == "mcp_leaks_supplied_value" && name == "get_item":
					data["auth"] = os.Getenv("LIVE_SUBJECT_API_KEY")
				case mode == "mcp_oversized_result" && name == "list_items":
					data["padding"] = strings.Repeat("x", 2*1024*1024+1)
				case mode == "mcp_budget_drops_signal" && name == "list_items":
					delete(data, "truncated")
				case mode == "mcp_always_truncates" && name == "list_items":
					data["truncated"] = true
				}
				b, err := json.Marshal(data)
				if err != nil {
					return failure()
				}
				result["content"] = []any{map[string]any{"type": "text", "text": string(b)}}
				return result
			},
			listing: func(req rpcRequest, response map[string]any) {
				data, ok := response["result"].(map[string]any)
				if mode == "mcp_empty_cursor" {
					if req.Params.Cursor == nil {
						data["nextCursor"] = ""
					} else if *req.Params.Cursor == "" {
						delete(response, "error")
						response["result"] = map[string]any{"tools": []any{tool("search_items", "query"), tool("create_item", "")}}
					}
					return
				}
				if !ok || req.Params.Cursor == nil {
					return
				}
				switch mode {
				case "mcp_listing_extra":
					data["tools"] = append(data["tools"].([]any), tool("debug_dump", ""))
				case "mcp_listing_missing":
					data["tools"] = []any{tool("create_item", "")}
				}
			},
			after: func(req rpcRequest, response map[string]any, out io.Writer) error {
				data, ok := response["result"].(map[string]any)
				if req.Method != "tools/list" || !ok || data["nextCursor"] != nil {
					return nil
				}
				switch mode {
				case "mcp_prints_noise":
					if !noisy {
						noisy = true
						_, err := fmt.Fprintln(out, "seeded non-RPC output")
						return err
					}
				case "mcp_warms_cache":
					if !warmed {
						warmed = true
						_, err := request(http.MethodGet, "/widgets")
						return err
					}
				}
				return nil
			},
		}
	}
}

func validMCPArguments(name string, args map[string]any) bool {
	switch name {
	case "get_item", "search_items":
		arg := "id"
		if name == "search_items" {
			arg = "query"
		}
		s, ok := args[arg].(string)
		return ok && s != "" && len(args) == 1
	case "create_item":
		if len(args) == 0 {
			return true
		}
		_, ok := args["grade"].(string)
		return ok && len(args) == 1
	case "list_items":
		for name, value := range args {
			n, ok := value.(float64)
			if (name != "max_items" && name != "max_bytes") || !ok || n < 1 || n >= float64(math.MaxInt) || math.Trunc(n) != n {
				return false
			}
		}
		return true
	}
	return false
}
