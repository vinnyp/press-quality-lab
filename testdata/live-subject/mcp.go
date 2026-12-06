package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Result  json.RawMessage `json:"result"`
	Error   json.RawMessage `json:"error"`
	Params  struct {
		ProtocolVersion string `json:"protocolVersion"`
		Meta            struct {
			ProtocolVersion string         `json:"protocolVersion"`
			Capabilities    map[string]any `json:"capabilities"`
		} `json:"_meta"`
		Cursor    *string        `json:"cursor"`
		Name      string         `json:"name"`
		Arguments map[string]any `json:"arguments"`
	} `json:"params"`
}

func rpcError(code int, message string) map[string]any {
	return map[string]any{"code": code, "message": message}
}
func serverInfo(version string) map[string]any {
	return map[string]any{"protocolVersion": version, "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "live-subject", "version": "1"}}
}
func tool(name, arg string) map[string]any {
	schema := map[string]any{"type": "object", "properties": map[string]any{}, "additionalProperties": false}
	if arg != "" {
		schema["properties"] = map[string]any{arg: map[string]any{"type": "string", "minLength": 1}}
		schema["required"] = []string{arg}
	}
	if name == "list_items" {
		schema["properties"] = map[string]any{
			"max_items": map[string]any{"type": "integer", "minimum": 1},
			"max_bytes": map[string]any{"type": "integer", "minimum": 1},
		}
	}
	if name == "create_item" {
		schema["properties"] = map[string]any{"grade": map[string]any{"type": "string"}}
	}
	return map[string]any{"name": name, "description": name, "inputSchema": schema}
}
func callTool(name string, args map[string]any) map[string]any {
	var data map[string]any
	var err error
	switch name {
	case "list_items":
		data, err = budgetList(args)
	case "create_item":
		path := "/widgets"
		if grade, present := args["grade"]; present {
			value, ok := grade.(string)
			if !ok || len(args) != 1 {
				err = fmt.Errorf("invalid create arguments")
				break
			}
			path += "?grade=" + url.QueryEscape(value)
		} else if len(args) != 0 {
			err = fmt.Errorf("invalid create arguments")
			break
		}
		data, err = request(http.MethodPost, path)
	case "get_item", "search_items":
		arg := "id"
		if name == "search_items" {
			arg = "query"
		}
		value, ok := args[arg].(string)
		if !ok || value == "" || len(args) != 1 {
			err = fmt.Errorf("one nonempty %s required", arg)
			break
		}
		if name == "get_item" {
			data, err = request(http.MethodGet, "/widgets/"+url.PathEscape(value))
		} else {
			data, err = list()
			if err == nil {
				filtered := []any{}
				rows, ok := data["records"].([]any)
				if !ok {
					err = fmt.Errorf("missing records")
					break
				}
				for _, row := range rows {
					b, marshalErr := json.Marshal(row)
					if marshalErr != nil {
						err = marshalErr
						break
					}
					if strings.Contains(strings.ToLower(string(b)), strings.ToLower(value)) {
						filtered = append(filtered, row)
					}
				}
				data["records"] = filtered
			}
		}
	default:
		err = fmt.Errorf("unknown tool")
	}
	if err != nil {
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": err.Error()}}}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return map[string]any{"isError": true, "content": []any{map[string]any{"type": "text", "text": "encoding failed"}}}
	}
	return map[string]any{"isError": false, "structuredContent": data, "content": []any{map[string]any{"type": "text", "text": string(b)}}}
}
func serveMCP(args []string, in io.Reader, out io.Writer) error {
	mode := "both"
	if len(args) == 2 && args[0] == "--mcp-revision" {
		mode = args[1]
	} else if len(args) != 0 {
		return fmt.Errorf("invalid MCP flags")
	}
	if mode != "both" && mode != "legacy" && mode != "current" {
		return fmt.Errorf("invalid MCP revision")
	}
	initialized, ready := false, false
	scanner := bufio.NewScanner(in)
	scanner.Buffer(make([]byte, 4096), 1024*1024)
	enc := json.NewEncoder(out)
	variant := newMCPVariant()
	for scanner.Scan() {
		var req rpcRequest
		response := map[string]any{"jsonrpc": "2.0", "id": nil}
		decodeErr := json.Unmarshal(scanner.Bytes(), &req)
		// A peer that requested input accepts the client's response to it.
		if decodeErr == nil && req.JSONRPC == "2.0" && req.Method == "" && (len(req.Result) > 0 || len(req.Error) > 0) {
			continue
		}
		if decodeErr != nil || req.JSONRPC != "2.0" || req.Method == "" {
			response["error"] = rpcError(-32700, "parse error")
		} else {
			if len(req.ID) > 0 {
				response["id"] = req.ID
			}
			if req.Method == "notifications/initialized" && len(req.ID) == 0 {
				ready = initialized
				continue
			}
			if len(req.ID) == 0 {
				continue
			}
			if variant.before != nil {
				skip, err := variant.before(req, out)
				if err != nil {
					return err
				}
				if skip {
					continue
				}
			}
			current := req.Params.Meta.ProtocolVersion == "2026-07-28" && req.Params.Meta.Capabilities != nil && mode != "legacy"
			switch req.Method {
			case "server/discover":
				if mode == "legacy" {
					response["error"] = rpcError(-32601, "method not found")
				} else if !current {
					response["error"] = rpcError(-32602, "unsupported protocol version")
				} else {
					response["result"] = serverInfo("2026-07-28")
				}
			case "initialize":
				v := req.Params.ProtocolVersion
				if mode == "current" {
					response["error"] = rpcError(-32601, "method not found")
				} else if v != "2025-11-25" && v != "2025-06-18" {
					response["error"] = rpcError(-32602, "unsupported protocol version")
				} else {
					initialized = true
					response["result"] = serverInfo(v)
				}
			default:
				if !current && !ready {
					response["error"] = rpcError(-32002, "not initialized")
					break
				}
				switch req.Method {
				case "tools/list":
					if req.Params.Cursor == nil {
						response["result"] = map[string]any{"tools": []any{tool("list_items", ""), tool("get_item", "id")}, "nextCursor": "2"}
					} else if *req.Params.Cursor == "2" {
						response["result"] = map[string]any{"tools": []any{tool("search_items", "query"), tool("create_item", "")}}
					} else {
						response["error"] = rpcError(-32602, "invalid cursor")
					}
					if variant.listing != nil {
						variant.listing(req, response)
					}
				case "tools/call":
					if variant.call != nil {
						response["result"] = variant.call(req.Params.Name, req.Params.Arguments)
					} else {
						response["result"] = callTool(req.Params.Name, req.Params.Arguments)
					}
				default:
					response["error"] = rpcError(-32601, "method not found")
				}
			}
		}
		if err := enc.Encode(response); err != nil {
			return err
		}
		if variant.after != nil {
			if err := variant.after(req, response, out); err != nil {
				return err
			}
		}
	}
	return scanner.Err()
}

// Budgeted reads fetch only the first page. Byte limits bound the encoded data.
func budgetList(args map[string]any) (map[string]any, error) {
	if len(args) == 0 {
		return list()
	}
	limits := map[string]int{}
	for name, value := range args {
		n, ok := value.(float64)
		if (name != "max_items" && name != "max_bytes") || !ok || n < 1 || n >= float64(math.MaxInt) || math.Trunc(n) != n {
			return nil, fmt.Errorf("invalid list budget")
		}
		limits[name] = int(n)
	}
	path := "/widgets"
	if n := limits["max_items"]; n > 0 {
		path += "?limit=" + strconv.Itoa(n)
	}
	data, err := request(http.MethodGet, path)
	if err != nil {
		return nil, err
	}
	rows, ok := data["records"].([]any)
	if !ok {
		return nil, fmt.Errorf("missing records")
	}
	data = map[string]any{"records": rows, "end": data["end"] == true, "source": "remote"}
	cut := data["end"] != true
	if n := limits["max_items"]; n > 0 && len(rows) > n {
		rows = rows[:n]
		cut = true
	}
	for {
		data["records"] = rows
		if cut {
			data["truncated"] = true
			data["end"] = false
		}
		b, err := json.Marshal(data)
		if err != nil {
			return nil, err
		}
		if n := limits["max_bytes"]; n == 0 || len(b) <= n {
			return data, nil
		}
		if len(rows) == 0 {
			return nil, fmt.Errorf("byte budget too small")
		}
		rows = rows[:len(rows)-1]
		cut = true
	}
}
