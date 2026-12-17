package steering

import (
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const controlID = "pql-0123456789abcdef0123456789abcdef"

func isolationObject(t *testing.T, s string) strictjson.Object {
	t.Helper()
	v, ok := strictjson.Read([]byte(s), strictjson.Bounds{Bytes: 2097152, Depth: 128, NumberChars: 4096, ExponentDigits: 6}, nil)
	o, isObject := v.(strictjson.Object)
	if !ok || !isObject {
		t.Fatal("invalid literal object")
	}
	return o
}
func passingIsolation(t *testing.T) (strictjson.Object, strictjson.Object, strictjson.Object) {
	t.Helper()
	return isolationObject(t, `{"commands":[{"builtin":true}],"output_style":"default","current_permission_mode":"default","models":[{"resolvedModel":"model"}]}`), isolationObject(t, `{"mcpServers":[{"name":"service","status":"connected","tools":[{"name":"echo"},{"name":"write"}]}]}`), isolationObject(t, `{"toolSearch":{"enabled":false},"mcpTools":[{"name":"mcp__service__echo","serverName":"service","tokens":100},{"name":"mcp__service__write","serverName":"service","tokens":100}],"categories":[{"id":"system_prompt"},{"id":"mcp_tools","tokens":200},{"id":"messages"},{"id":"autocompact_buffer"},{"id":"free_space"}],"agents":[],"memoryFiles":[],"mcpInstructions":[]}`)
}
func proofPaths() []string {
	return []string{"commands", "output_style", "current_permission_mode", "models", "mcpServers", "toolSearch.enabled", "mcpTools", "tools", "categories", "agents", "memoryFiles", "mcpInstructions"}
}
func assertProof(t *testing.T, i, s, c strictjson.Object, instructions any, failed ...string) {
	t.Helper()
	rows := IsolationProof(i, s, c, []string{"echo", "write"}, instructions)
	paths := proofPaths()
	if len(rows) != 12 {
		t.Fatalf("row count %d", len(rows))
	}
	for n, r := range rows {
		reply := "get_context_usage"
		if n < 4 {
			reply = "initialize"
		} else if n == 4 {
			reply = "mcp_status"
		}
		held := true
		for _, p := range failed {
			if p == paths[n] {
				held = false
			}
		}
		want := IsolationRow{Reply: reply, Path: paths[n], Held: held}
		if !held {
			want.Reason = "missing, malformed, or disallowed " + paths[n]
		}
		if !reflect.DeepEqual(r, want) {
			t.Errorf("row %d: %+v want %+v", n, r, want)
		}
	}
}
func TestIsolationRows(t *testing.T) {
	i, s, c := passingIsolation(t)
	assertProof(t, i, s, c, nil)
	for _, path := range proofPaths() {
		t.Run(strings.ReplaceAll(path, ".", "_"), func(t *testing.T) {
			i, s, c := passingIsolation(t)
			switch path {
			case "commands":
				i[path] = strictjson.Array{strictjson.Object{"builtin": false}}
			case "output_style", "current_permission_mode":
				i[path] = "other"
			case "models":
				i[path] = strictjson.Array{strictjson.Object{"resolvedModel": true}}
			case "mcpServers":
				s[path] = strictjson.Array{}
			case "toolSearch.enabled":
				c["toolSearch"] = strictjson.Object{"enabled": true}
			case "mcpTools":
				c[path] = strictjson.Array{strictjson.Object{"name": "mcp__service__other", "serverName": "service", "tokens": strictjson.Number("100")}, strictjson.Object{"name": "mcp__service__write", "serverName": "service", "tokens": strictjson.Number("100")}}
			case "tools":
				c[path] = strictjson.Array{strictjson.Object{"name": "other"}}
			case "categories":
				c[path] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number("189")}}
			case "agents", "memoryFiles":
				c[path] = strictjson.Array{strictjson.Object{}}
			case "mcpInstructions":
				c[path] = strictjson.Array{strictjson.Object{"serverName": "service"}}
			}
			assertProof(t, i, s, c, nil, path)
		})
	}
}
func TestIsolationMissingAndWrongTypes(t *testing.T) {
	i, s, c := passingIsolation(t)
	assertProof(t, i, s, c, nil)
	for _, path := range proofPaths() {
		t.Run(strings.ReplaceAll(path, ".", "_"), func(t *testing.T) {
			for _, missing := range []bool{true, false} {
				if path == "tools" && missing {
					continue
				}
				i, s, c := passingIsolation(t)
				o := c
				key := path
				if path == "toolSearch.enabled" {
					key = "toolSearch"
				}
				if path == "commands" || path == "output_style" || path == "current_permission_mode" || path == "models" {
					o = i
				}
				if path == "mcpServers" {
					o = s
				}
				if missing {
					delete(o, key)
				} else {
					o[key] = "private_account_value"
				}
				failed := []string{path}
				if path == "mcpTools" {
					failed = append(failed, "categories")
				}
				assertProof(t, i, s, c, nil, failed...)
			}
		})
	}
	i, s, c = passingIsolation(t)
	c["tools"] = nil
	assertProof(t, i, s, c, nil, "tools")
	rows := IsolationProof(nil, nil, nil, nil, nil)
	if len(rows) != 12 {
		t.Fatal("row count")
	}
	for _, r := range rows {
		if r.Held || r.Reason == "" {
			t.Fatalf("absent reply %+v", r)
		}
	}
}
func TestIsolationToolSets(t *testing.T) {
	i, s, c := passingIsolation(t)
	assertProof(t, i, s, c, nil)
	for _, source := range []string{"mcpServers", "mcpTools"} {
		for _, edit := range []string{"Extra", "Missing", "Duplicate", "WrongName", "WrongType", "MissingName"} {
			t.Run(source+"_"+edit, func(t *testing.T) {
				i, s, c := passingIsolation(t)
				o := c
				key := "mcpTools"
				if source == "mcpServers" {
					a, ok := s[source].(strictjson.Array)
					if !ok {
						t.Fatal("servers")
					}
					o, ok = a[0].(strictjson.Object)
					if !ok {
						t.Fatal("server")
					}
					key = "tools"
				}
				a, ok := o[key].(strictjson.Array)
				if !ok {
					t.Fatal("tools")
				}
				switch edit {
				case "Extra":
					name := "other"
					if source == "mcpTools" {
						name = "mcp__service__other"
					}
					a = append(a, strictjson.Object{"name": name, "serverName": "service", "tokens": strictjson.Number("0")})
				case "Missing":
					a = a[:1]
				case "Duplicate":
					a[1] = a[0]
				case "WrongName":
					v, ok := a[0].(strictjson.Object)
					if !ok {
						t.Fatal("tool")
					}
					v["name"] = "other"
				case "WrongType":
					a[0] = true
				case "MissingName":
					v, ok := a[0].(strictjson.Object)
					if !ok {
						t.Fatal("tool")
					}
					delete(v, "name")
				}
				o[key] = a
				failed := []string{source}
				if source == "mcpTools" && edit == "WrongType" {
					failed = append(failed, "categories")
				}
				assertProof(t, i, s, c, nil, failed...)
			})
		}
	}
	for _, edit := range []string{"SecondServer", "OtherName", "NotConnected", "WrongServerName", "WrongPrefix"} {
		t.Run(edit, func(t *testing.T) {
			i, s, c := passingIsolation(t)
			a, ok := s["mcpServers"].(strictjson.Array)
			if !ok {
				t.Fatal("servers")
			}
			server, ok := a[0].(strictjson.Object)
			if !ok {
				t.Fatal("server")
			}
			failed := "mcpServers"
			switch edit {
			case "SecondServer":
				s["mcpServers"] = append(a, a[0])
			case "OtherName":
				server["name"] = "other"
			case "NotConnected":
				server["status"] = "pending"
			default:
				tools, ok := c["mcpTools"].(strictjson.Array)
				if !ok {
					t.Fatal("tools")
				}
				tool, ok := tools[0].(strictjson.Object)
				if !ok {
					t.Fatal("tool")
				}
				if edit == "WrongServerName" {
					tool["serverName"] = "other"
				} else {
					tool["name"] = "echo"
				}
				failed = "mcpTools"
			}
			assertProof(t, i, s, c, nil, failed)
		})
	}
}
func TestIsolationToolsAndInstructions(t *testing.T) {
	i, s, c := passingIsolation(t)
	c["tools"] = strictjson.Array{}
	assertProof(t, i, s, c, nil)
	for _, row := range []struct {
		name, value  string
		instructions any
		failed       bool
	}{{"NullEmpty", `[]`, nil, false}, {"NullEntry", `[{"serverName":"service"}]`, nil, true}, {"StringEmpty", `[]`, "instructions", false}, {"StringService", `[{"serverName":"service"},{"serverName":"service"}]`, "instructions", false}, {"StringOther", `[{"serverName":"other"}]`, "instructions", true}, {"StringMissing", `[{}]`, "instructions", true}} {
		t.Run(row.name, func(t *testing.T) {
			i, s, c := passingIsolation(t)
			o := isolationObject(t, `{"value":`+row.value+`}`)
			c["mcpInstructions"] = o["value"]
			var failed []string
			if row.failed {
				failed = []string{"mcpInstructions"}
			}
			assertProof(t, i, s, c, row.instructions, failed...)
		})
	}
}
func TestIsolationTokenThreshold(t *testing.T) {
	i, s, c := passingIsolation(t)
	assertProof(t, i, s, c, nil)
	for _, row := range []struct {
		name, sum, count string
		held             bool
	}{{"Exact95", "200", "190", true}, {"Below95", "200", "189", false}, {"RoundedUp", "201", "191", true}, {"RoundedDown", "201", "190", false}, {"HugePass", "200000000000000000000000000000000000000", "190000000000000000000000000000000000000", true}, {"HugeWrap", "18446744073709551616", "0", false}, {"HugeFail", "200000000000000000000000000000000000000", "189999999999999999999999999999999999999", false}, {"Zero", "0", "0", true}, {"IntegralDecimal", "2e2", "190.0", true}, {"SmallExponent", "1e3", "950", true}, {"FourExponentDigits", "1e0003", "950", true}, {"FourLargeExponent", "1e9999", "1e9999", true}, {"HugeUpperExponent", "1E999999", "1E999999", false}, {"SignedExponent", "1e+0003", "950", true}, {"NegativeExponent", "1e-0003", "0.00095", true}, {"LongSignedExponent", "1e-00000", "1", false}, {"HugeExponent", "1e999999", "1e999999", false}, {"LongZeroExponent", "1e00000", "1", false}, {"CategoryHugeExponent", "200", "1e999999", false}, {"NegativeTool", "-1", "200", false}, {"FractionTool", "1.5", "200", true}, {"NegativeCategory", "200", "-1", false}, {"FractionCategory", "200", "190.5", true}, {"FractionBelow", "200", "189.999", false}, {"DecimalExact", "0.1", "0.285", true}, {"DecimalBelow", "0.1", "0.2849", false}} {
		t.Run(row.name, func(t *testing.T) {
			i, s, c := passingIsolation(t)
			tools, ok := c["mcpTools"].(strictjson.Array)
			if !ok {
				t.Fatal("tools")
			}
			first, ok := tools[0].(strictjson.Object)
			if !ok {
				t.Fatal("tool")
			}
			second, ok := tools[1].(strictjson.Object)
			if !ok {
				t.Fatal("tool")
			}
			first["tokens"] = strictjson.Number(row.sum)
			second["tokens"] = strictjson.Number("0")
			if strings.HasPrefix(row.name, "Decimal") {
				second["tokens"] = strictjson.Number("0.2")
			}
			c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number(row.count)}}
			var failed []string
			if !row.held {
				failed = []string{"categories"}
			}
			assertProof(t, i, s, c, nil, failed...)
		})
	}
	for _, edit := range []string{"Unknown", "Duplicate", "Missing", "TokenMissing", "TokenString", "ToolTokenMissing", "ToolTokenString"} {
		t.Run(edit, func(t *testing.T) {
			i, s, c := passingIsolation(t)
			switch edit {
			case "Unknown":
				c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number("200")}, strictjson.Object{"id": "other"}}
			case "Duplicate":
				c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number("200")}, strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number("200")}}
			case "Missing":
				c["categories"] = strictjson.Array{}
			case "TokenMissing":
				c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools"}}
			case "TokenString":
				c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": "200"}}
			default:
				a, ok := c["mcpTools"].(strictjson.Array)
				if !ok {
					t.Fatal("tools")
				}
				o, ok := a[0].(strictjson.Object)
				if !ok {
					t.Fatal("tool")
				}
				if edit == "ToolTokenMissing" {
					delete(o, "tokens")
				} else {
					o["tokens"] = "100"
				}
			}
			assertProof(t, i, s, c, nil, "categories")
		})
	}
}

func TestControlWire(t *testing.T) {
	for _, subtype := range []string{"initialize", "mcp_status", "get_context_usage"} {
		got, err := ControlRequest(controlID, subtype)
		want := `{"request":{"subtype":"` + subtype + `"},"request_id":"pql-0123456789abcdef0123456789abcdef","type":"control_request"}` + "\n"
		if err != nil || string(got) != want {
			t.Fatalf("request %s: %v", got, err)
		}
	}
	if _, err := ControlRequest(controlID, "other"); err == nil || !strings.Contains(err.Error(), "subtype") {
		t.Fatalf("error %v", err)
	}
	for _, id := range []string{"", "pql-0123456789abcdef0123456789abcde", "pql-0123456789abcdef0123456789abcdef0", "PQL-0123456789abcdef0123456789abcdef", "pql-0123456789Abcdef0123456789abcdef", "pql-0123456789gbcdef0123456789abcdef"} {
		if ValidControlID(id) {
			t.Fatalf("invalid id accepted %q", id)
		}
		if _, err := ControlRequest(id, "initialize"); err == nil || !strings.Contains(err.Error(), "request_id") {
			t.Fatalf("error %v", err)
		}
	}
	if !ValidControlID(controlID) {
		t.Fatal("valid id refused")
	}
	good := `{"type":"control_response","response":{"subtype":"success","request_id":"pql-0123456789abcdef0123456789abcdef","response":{"models":[]}}}`
	got, err := ControlReply([]byte(good+"\n"), controlID)
	if err != nil || !reflect.DeepEqual(got, strictjson.Object{"models": strictjson.Array{}}) {
		t.Fatalf("reply %v: %v", got, err)
	}
	for _, row := range []struct{ name, line, reason string }{{"NotJSON", "{", "one JSON object"}, {"Array", "[]", "one JSON object"}, {"TwoObjects", good + good, "one JSON object"}, {"Duplicate", strings.Replace(good, `"type":"control_response"`, `"type":"control_response","type":"control_response"`, 1), "one JSON object"}, {"WrongType", strings.Replace(good, "control_response", "other", 1), "wrong type"}, {"WrongID", strings.Replace(good, controlID, "private_account_value", 1), "wrong request_id"}, {"WrongSubtype", strings.Replace(good, "success", "private_account_value", 1), "subtype is not success"}, {"MissingBody", strings.Replace(good, `{"models":[]}`, `null`, 1), "no object in response.response"}, {"MissingEnvelope", `{"type":"control_response"}`, "response is not an object"}} {
		t.Run(row.name, func(t *testing.T) {
			_, err := ControlReply([]byte(row.line), controlID)
			if err == nil || err.Error() != row.reason && !strings.Contains(err.Error(), row.reason) {
				t.Fatalf("error %v want %s", err, row.reason)
			}
			if strings.Contains(err.Error(), "private_account_value") {
				t.Fatal("reply content disclosed")
			}
		})
	}
	if _, err := ControlReply([]byte(good), "bad"); err == nil || err.Error() != "invalid expected request_id" {
		t.Fatalf("error %v", err)
	}
}
func TestMCPServiceStatus(t *testing.T) {
	for _, status := range []string{"pending", "connected", "failed", "other", ""} {
		o := strictjson.Object{"mcpServers": strictjson.Array{strictjson.Object{"name": "other", "status": "connected"}, strictjson.Object{"name": "service", "status": status}}}
		got, ok := MCPServiceStatus(o)
		if !ok || got != status {
			t.Fatalf("status %q %v", got, ok)
		}
	}
	for _, s := range []string{`{}`, `{"mcpServers":null}`, `{"mcpServers":[null]}`, `{"mcpServers":[{"name":"other","status":"connected"}]}`, `{"mcpServers":[{"name":"service","status":true}]}`} {
		if got, ok := MCPServiceStatus(isolationObject(t, s)); ok || got != "" {
			t.Fatalf("status %q %v", got, ok)
		}
	}
}

func TestSealedCaptureIsolation(t *testing.T) {
	paths, err := filepath.Glob("../../docs/specs/steering-collection-1.0/captures/*/meta.json")
	if err != nil || len(paths) == 0 {
		t.Fatalf("capture inventory: %v", err)
	}
	ordinary := 0
	for _, path := range paths {
		metaBytes, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		meta := isolationObject(t, string(metaBytes))
		if meta["source"] != "probe" {
			continue
		}
		ordinary++
		data, err := os.ReadFile(filepath.Join(filepath.Dir(path), "control.jsonl"))
		if err != nil {
			t.Fatal(err)
		}
		bodies := map[string]strictjson.Object{}
		for _, line := range bytes.Split(bytes.TrimSpace(data), []byte{'\n'}) {
			wrapper := isolationObject(t, string(line))
			request, ok := wrapper["request"].(string)
			if !ok {
				t.Fatal("capture request")
			}
			response, ok := wrapper["response"].(strictjson.Object)
			if !ok {
				t.Fatal("capture response")
			}
			envelope, ok := response["response"].(strictjson.Object)
			if !ok {
				t.Fatal("capture envelope")
			}
			body, ok := envelope["response"].(strictjson.Object)
			if !ok {
				t.Fatal("capture body")
			}
			bodies[request] = body
		}
		status := bodies["mcp_status"]
		servers, ok := status["mcpServers"].(strictjson.Array)
		if !ok || len(servers) != 1 {
			t.Fatal("capture servers")
		}
		server, ok := servers[0].(strictjson.Object)
		if !ok {
			t.Fatal("capture server")
		}
		tools, ok := server["tools"].(strictjson.Array)
		if !ok {
			t.Fatal("capture tools")
		}
		names := []string{}
		for _, v := range tools {
			o, ok := v.(strictjson.Object)
			if !ok {
				t.Fatal("capture tool")
			}
			name, ok := o["name"].(string)
			if !ok {
				t.Fatal("capture tool name")
			}
			names = append(names, name)
		}
		rows := IsolationProof(bodies["initialize"], status, bodies["get_context_usage"], names, nil)
		if len(rows) != 12 {
			t.Fatal("capture rows")
		}
		for _, r := range rows {
			if !r.Held {
				t.Errorf("%s: %+v", filepath.Base(filepath.Dir(path)), r)
			}
		}
	}
	if ordinary != 10 {
		t.Fatalf("ordinary capture count %d want 10", ordinary)
	}
}

func TestControlReplyBounds(t *testing.T) {
	prefix := `{"type":"control_response","response":{"subtype":"success","request_id":"pql-0123456789abcdef0123456789abcdef","response":{"models":[]},"ignored":`
	for _, row := range []struct {
		name, value string
		accepted    bool
	}{
		{"LargeReply", `"` + strings.Repeat("x", 2097153) + `"`, true},
		{"DeepIgnored", strings.Repeat("[", 200) + "0" + strings.Repeat("]", 200), true},
		{"DepthAtLimit", strings.Repeat("[", 510) + "0" + strings.Repeat("]", 510), true},
		{"DepthPastLimit", strings.Repeat("[", 511) + "0" + strings.Repeat("]", 511), false},
		{"NumberAtLimit", strings.Repeat("1", 4096), true},
		{"NumberPastLimit", strings.Repeat("1", 4097), false},
		{"ExponentAtLimit", "1e000001", true},
		{"ExponentPastLimit", "1e0000001", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			body, err := ControlReply([]byte(prefix+row.value+"}}"), controlID)
			if row.accepted {
				if err != nil || !reflect.DeepEqual(body, strictjson.Object{"models": strictjson.Array{}}) {
					t.Fatalf("reply refused or changed: %v", err)
				}
			} else if err == nil || err.Error() != "reply is not one JSON object" {
				t.Fatalf("number bound not enforced: %v", err)
			}
		})
	}
}

func TestIsolationManyHugeExponents(t *testing.T) {
	i, s, c := passingIsolation(t)
	assertProof(t, i, s, c, nil)
	names := make([]string, 2000)
	tools := make(strictjson.Array, 2000)
	statusTools := make(strictjson.Array, 2000)
	for n := range names {
		names[n] = fmt.Sprintf("tool%d", n)
		tools[n] = strictjson.Object{"name": "mcp__service__" + names[n], "serverName": "service", "tokens": strictjson.Number("100")}
		statusTools[n] = strictjson.Object{"name": names[n]}
	}
	c["mcpTools"] = tools
	s["mcpServers"] = strictjson.Array{strictjson.Object{"name": "service", "status": "connected", "tools": statusTools}}
	for _, huge := range []bool{false, true} {
		token, category := "100", "200000"
		if huge {
			token, category = "1e999999", "2000e999999"
		}
		for _, value := range tools {
			tool, ok := value.(strictjson.Object)
			if !ok {
				t.Fatal("tool fixture")
			}
			tool["tokens"] = strictjson.Number(token)
		}
		c["categories"] = strictjson.Array{strictjson.Object{"id": "mcp_tools", "tokens": strictjson.Number(category)}}
		// The huge number is valid JSON and must reach the token-count check.
		wire := `{"type":"control_response","response":{"subtype":"success","request_id":"` + controlID + `","response":` + string(strictjson.Write(c)) + `}}`
		body, err := ControlReply([]byte(wire), controlID)
		if err != nil {
			t.Fatal(err)
		}
		rows := IsolationProof(i, s, body, names, nil)
		if len(rows) != 12 {
			t.Fatal(rows)
		}
		for n, row := range rows {
			path := proofPaths()[n]
			reply := "get_context_usage"
			if n < 4 {
				reply = "initialize"
			} else if n == 4 {
				reply = "mcp_status"
			}
			want := IsolationRow{Reply: reply, Path: path, Held: true}
			if huge && path == "categories" {
				want.Held = false
				want.Reason = "missing, malformed, or disallowed categories"
			}
			if row != want {
				t.Fatalf("huge %v: %+v want %+v", huge, row, want)
			}
		}
	}
}
