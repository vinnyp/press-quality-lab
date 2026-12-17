package steering

import (
	"fmt"
	"math/big"
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// ValidControlID checks LS18's request-id spelling; callers supply fresh ids.
func ValidControlID(id string) bool {
	if len(id) != 36 || !strings.HasPrefix(id, "pql-") {
		return false
	}
	for _, c := range id[4:] {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// ControlRequest returns exactly one LS18 request line.
func ControlRequest(id, subtype string) ([]byte, error) {
	if !ValidControlID(id) {
		return nil, fmt.Errorf("invalid request_id")
	}
	switch subtype {
	case "initialize", "mcp_status", "get_context_usage":
	default:
		return nil, fmt.Errorf("invalid subtype")
	}
	return strictjson.Write(strictjson.Object{"type": "control_request", "request_id": id, "request": strictjson.Object{"subtype": subtype}}), nil
}

// controlReplyMaxBytes is the stream bound from steering collection 1.0 trials.md.
const controlReplyMaxBytes = 67108864

// ControlReply reads one successful reply and returns its B object. Errors never
// include values from a reply, which may contain account information.
func ControlReply(line []byte, expectedID string) (strictjson.Object, error) {
	if !ValidControlID(expectedID) {
		return nil, fmt.Errorf("invalid expected request_id")
	}
	value, ok := strictjson.Read(line, strictjson.Bounds{Bytes: controlReplyMaxBytes, Depth: 512, NumberChars: 4096, ExponentDigits: 6}, nil)
	root, object := value.(strictjson.Object)
	if !ok || !object {
		return nil, fmt.Errorf("reply is not one JSON object")
	}
	if root["type"] != "control_response" {
		return nil, fmt.Errorf("wrong type")
	}
	response, ok := root["response"].(strictjson.Object)
	if !ok {
		return nil, fmt.Errorf("response is not an object")
	}
	if response["request_id"] != expectedID {
		return nil, fmt.Errorf("wrong request_id")
	}
	if response["subtype"] != "success" {
		return nil, fmt.Errorf("subtype is not success")
	}
	body, ok := response["response"].(strictjson.Object)
	if !ok {
		return nil, fmt.Errorf("no object in response.response")
	}
	return body, nil
}

// IsolationRow reports one LS18 table predicate, without deciding a verdict.
type IsolationRow struct {
	Reply, Path string
	Held        bool
	Reason      string
}

// IsolationProof evaluates all LS18 rows in table order. Instructions is the
// served list's string or null; no reply value is included in a failure reason.
func IsolationProof(initialize, status, context strictjson.Object, served []string, instructions any) []IsolationRow {
	rows := make([]IsolationRow, 0, 12)
	add := func(reply, path string, held bool) {
		reason := ""
		if !held {
			reason = "missing, malformed, or disallowed " + path
		}
		rows = append(rows, IsolationRow{reply, path, held, reason})
	}
	add("initialize", "commands", objectEntries(initialize["commands"], func(o strictjson.Object) bool { return o["builtin"] == true }))
	add("initialize", "output_style", initialize["output_style"] == "default")
	add("initialize", "current_permission_mode", initialize["current_permission_mode"] == "default")
	add("initialize", "models", objectEntries(initialize["models"], func(o strictjson.Object) bool { _, ok := o["resolvedModel"].(string); return ok }))
	servers, ok := status["mcpServers"].(strictjson.Array)
	serverOK := false
	if ok && len(servers) == 1 {
		s, isObject := servers[0].(strictjson.Object)
		serverOK = isObject && s["name"] == "service" && s["status"] == "connected" && toolNames(s["tools"], served, false)
	}
	add("mcp_status", "mcpServers", serverOK)
	search, searchOK := context["toolSearch"].(strictjson.Object)
	add("get_context_usage", "toolSearch.enabled", searchOK && search["enabled"] == false)
	add("get_context_usage", "mcpTools", toolNames(context["mcpTools"], served, true))
	tools, present := context["tools"]
	add("get_context_usage", "tools", context != nil && (!present || emptyArray(tools)))
	add("get_context_usage", "categories", loadedTokens(context))
	add("get_context_usage", "agents", emptyArray(context["agents"]))
	add("get_context_usage", "memoryFiles", emptyArray(context["memoryFiles"]))
	instructionOK := false
	if instructions == nil {
		instructionOK = emptyArray(context["mcpInstructions"])
	} else if _, ok := instructions.(string); ok {
		instructionOK = objectEntries(context["mcpInstructions"], func(o strictjson.Object) bool { return o["serverName"] == "service" })
	}
	add("get_context_usage", "mcpInstructions", instructionOK)
	return rows
}

func objectEntries(value any, predicate func(strictjson.Object) bool) bool {
	a, ok := value.(strictjson.Array)
	if !ok {
		return false
	}
	for _, v := range a {
		o, ok := v.(strictjson.Object)
		if !ok || !predicate(o) {
			return false
		}
	}
	return true
}
func emptyArray(value any) bool { a, ok := value.(strictjson.Array); return ok && len(a) == 0 }
func toolNames(value any, served []string, prefixed bool) bool {
	names := map[string]bool{}
	for _, name := range served {
		if names[name] {
			return false
		}
		names[name] = true
	}
	a, ok := value.(strictjson.Array)
	if !ok || len(a) != len(served) {
		return false
	}
	for _, v := range a {
		o, ok := v.(strictjson.Object)
		if !ok {
			return false
		}
		name, ok := o["name"].(string)
		if !ok {
			return false
		}
		if prefixed {
			if o["serverName"] != "service" || !strings.HasPrefix(name, "mcp__service__") {
				return false
			}
			name = strings.TrimPrefix(name, "mcp__service__")
		}
		if !names[name] {
			return false
		}
		delete(names, name)
	}
	return len(names) == 0
}

func tokenCount(value any) (*big.Rat, bool) {
	n, ok := value.(strictjson.Number)
	if !ok {
		return nil, false
	}
	if exponent := strings.IndexAny(string(n), "eE"); exponent >= 0 {
		digits := strings.TrimPrefix(strings.TrimPrefix(string(n)[exponent+1:], "+"), "-")
		if len(digits) > 4 {
			return nil, false
		}
	}
	r, ok := new(big.Rat).SetString(string(n))
	if !ok || r.Sign() < 0 {
		return nil, false
	}
	return r, true
}
func loadedTokens(context strictjson.Object) bool {
	sum := new(big.Rat)
	if !objectEntries(context["mcpTools"], func(o strictjson.Object) bool {
		n, ok := tokenCount(o["tokens"])
		if ok {
			sum.Add(sum, n)
		}
		return ok
	}) {
		return false
	}
	count := 0
	category := new(big.Rat)
	valid := objectEntries(context["categories"], func(o strictjson.Object) bool {
		switch o["id"] {
		case "system_prompt", "messages", "autocompact_buffer", "free_space":
			return true
		case "mcp_tools":
			count++
			n, ok := tokenCount(o["tokens"])
			if ok {
				category.Set(n)
			}
			return ok
		default:
			return false
		}
	})
	return valid && count == 1 && new(big.Rat).Mul(category, big.NewRat(100, 1)).Cmp(new(big.Rat).Mul(sum, big.NewRat(95, 1))) >= 0
}

// MCPServiceStatus reads the service status without conflating polling states.
func MCPServiceStatus(body strictjson.Object) (string, bool) {
	servers, ok := body["mcpServers"].(strictjson.Array)
	if !ok {
		return "", false
	}
	for _, v := range servers {
		s, ok := v.(strictjson.Object)
		if ok && s["name"] == "service" {
			status, ok := s["status"].(string)
			return status, ok
		}
	}
	return "", false
}
