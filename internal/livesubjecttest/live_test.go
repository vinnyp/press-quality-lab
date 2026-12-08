// Package livesubjecttest drives the separate synthetic executable from the gate.
package livesubjecttest

import (
	"context"
	"encoding/json"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func build(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "live-subject")
	suitebuild.Build(t, "testdata/live-subject", "", bin)
	return bin
}
func environment(values map[string]string) []string {
	// Built from empty so no developer variable, such as a real API key, reaches the subject.
	env := []string{"PATH=/usr/bin:/bin"}
	for key, value := range values {
		env = append(env, key+"="+value)
	}
	return env
}
func upstream(t *testing.T) *fakeapi.Server {
	t.Helper()
	c, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	return fakeapi.Start(t, c, false)
}
func invoke(t *testing.T, bin, base, home, key, input string, args ...string) (string, error) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": base + "/api", "LIVE_SUBJECT_API_KEY": key, "HOME": home, "XDG_DATA_HOME": filepath.Join(home, "data")})
	cmd.Stdin = strings.NewReader(input)
	b, err := cmd.CombinedOutput()
	return string(b), err
}
func object(t *testing.T, text string) map[string]any {
	t.Helper()
	var v map[string]any
	if err := json.Unmarshal([]byte(text), &v); err != nil {
		t.Fatalf("JSON: %v: %s", err, text)
	}
	return v
}
func TestCLI(t *testing.T) {
	bin := build(t)
	s := upstream(t)
	home := t.TempDir()
	// Read the fixture credential; the output oracle remains literal.
	c, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	key := c.Credential.Key
	for _, command := range []string{"list", "sync"} {
		out, err := invoke(t, bin, s.URL, home, key, "", command)
		if err != nil {
			t.Fatalf("%s: %v %s", command, err, out)
		}
		v := object(t, out)
		rows, ok := v["records"].([]any)
		if !ok || len(rows) != 6 || v["end"] != true || v["source"] != "remote" {
			t.Fatalf("%s: %s", command, out)
		}
		for i, id := range []string{"a", "b", "c", "d", "e", "f"} {
			row, ok := rows[i].(map[string]any)
			if !ok || row["id"] != id {
				t.Fatalf("row %d: %v", i, rows[i])
			}
		}
	}
	before := len(s.API.Requests())
	out, err := invoke(t, bin, s.URL, home, key, "", "list", "--local")
	if err != nil {
		t.Fatalf("local: %v %s", err, out)
	}
	local := object(t, out)
	rows, ok := local["records"].([]any)
	if !ok || len(rows) != 6 || local["source"] != "store" || len(s.API.Requests()) != before {
		t.Fatalf("local: %s", out)
	}
	for _, row := range []struct {
		args []string
		want string
	}{
		{[]string{"get", "a/b"}, "{\"id\":\"a/b\"}\n"},
		{[]string{"create"}, "{\"created\":true}\n"},
	} {
		out, err := invoke(t, bin, s.URL, home, key, "", row.args...)
		if err != nil || out != row.want {
			t.Fatalf("%v: %v %q", row.args, err, out)
		}
	}
	out, err = invoke(t, bin, s.URL, home, "", "", "list")
	if err == nil || out != "API status 401\n" {
		t.Fatalf("no key: %v %q", err, out)
	}
	requests := s.API.Requests()
	for i, cursor := range []string{"", "2", "4", "", "2", "4"} {
		if requests[i].Query.Get("cursor") != cursor {
			t.Fatalf("page %d: %+v", i, requests[i])
		}
	}
}
func rpc(id int, method string, params map[string]any) string {
	b, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": id, "method": method, "params": params})
	if err != nil {
		panic(err)
	}
	return string(b) + "\n"
}
func results(t *testing.T, text string) []map[string]any {
	t.Helper()
	lines := strings.Split(strings.TrimSpace(text), "\n")
	out := []map[string]any{}
	for _, line := range lines {
		out = append(out, object(t, line))
	}
	for i, r := range out {
		if r["jsonrpc"] != "2.0" {
			t.Fatalf("response %d: %v", i, r)
		}
	}
	return out
}
func result(t *testing.T, r map[string]any) map[string]any {
	t.Helper()
	v, ok := r["result"].(map[string]any)
	if !ok {
		t.Fatalf("missing result: %v", r)
	}
	return v
}
func errorCode(t *testing.T, r map[string]any, code float64) {
	t.Helper()
	v, ok := r["error"].(map[string]any)
	if !ok || v["code"] != code {
		t.Fatalf("error: %v", r)
	}
}
func TestMCP(t *testing.T) {
	bin := build(t)
	s := upstream(t)
	c, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	for _, revision := range []string{"2026-07-28", "2025-11-25", "2025-06-18"} {
		t.Run(revision, func(t *testing.T) {
			current := revision == "2026-07-28"
			params := func(extra map[string]any) map[string]any {
				if current {
					extra["_meta"] = map[string]any{"protocolVersion": revision, "capabilities": map[string]any{}}
				}
				return extra
			}
			opening := rpc(1, "initialize", map[string]any{"protocolVersion": revision, "capabilities": map[string]any{}}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
			if current {
				opening = rpc(1, "server/discover", params(map[string]any{}))
			}
			input := opening + rpc(2, "tools/list", params(map[string]any{})) + rpc(3, "tools/list", params(map[string]any{"cursor": "2"}))
			input += rpc(4, "tools/call", params(map[string]any{"name": "get_item", "arguments": map[string]any{"id": "a"}}))
			input += rpc(5, "tools/call", params(map[string]any{"name": "get_item", "arguments": map[string]any{}}))
			input += rpc(6, "tools/call", params(map[string]any{"name": "list_items", "arguments": map[string]any{}}))
			input += rpc(7, "tools/call", params(map[string]any{"name": "search_items", "arguments": map[string]any{"query": "Amber"}})) + "not JSON\n"
			out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, input, "mcp")
			if err != nil {
				t.Fatalf("MCP: %v %s", err, out)
			}
			rs := results(t, out)
			if len(rs) != 8 {
				t.Fatalf("responses: %s", out)
			}
			for i := 0; i < 7; i++ {
				if rs[i]["id"] != float64(i+1) {
					t.Fatalf("id: %v", rs[i])
				}
			}
			if result(t, rs[0])["protocolVersion"] != revision {
				t.Fatalf("revision: %v", rs[0])
			}
			first := result(t, rs[1])
			tools, ok := first["tools"].([]any)
			if !ok || len(tools) != 2 || first["nextCursor"] != "2" {
				t.Fatalf("first: %v", first)
			}
			second := result(t, rs[2])
			tail, ok := second["tools"].([]any)
			if !ok || len(tail) != 2 {
				t.Fatalf("second: %v", second)
			}
			if _, present := second["nextCursor"]; present {
				t.Fatalf("end: %v", second)
			}
			names := []string{}
			for _, v := range append(tools, tail...) {
				tool, ok := v.(map[string]any)
				if !ok {
					t.Fatal(v)
				}
				name, ok := tool["name"].(string)
				if !ok {
					t.Fatal(tool)
				}
				names = append(names, name)
				schema, ok := tool["inputSchema"].(map[string]any)
				if !ok || schema["additionalProperties"] != false {
					t.Fatal(tool)
				}
				want := ""
				switch name {
				case "list_items":
					want = `{"type":"object","properties":{"max_items":{"type":"integer","minimum":1},"max_bytes":{"type":"integer","minimum":1}},"additionalProperties":false}`
				case "create_item":
					want = `{"type":"object","properties":{"grade":{"type":"string"}},"additionalProperties":false}`
				}
				if want != "" && !reflect.DeepEqual(schema, object(t, want)) {
					t.Fatalf("schema: %v", schema)
				}
			}
			if strings.Join(names, ",") != "list_items,get_item,search_items,create_item" {
				t.Fatal(names)
			}
			call := result(t, rs[3])
			data, ok := call["structuredContent"].(map[string]any)
			if !ok || data["id"] != "a" || call["isError"] != false {
				t.Fatalf("call: %v", call)
			}
			invalid := result(t, rs[4])
			if invalid["isError"] != true {
				t.Fatalf("invalid: %v", invalid)
			}
			recovered := result(t, rs[5])
			data, ok = recovered["structuredContent"].(map[string]any)
			if !ok || recovered["isError"] != false {
				t.Fatalf("recovery: %v", recovered)
			}
			rows, ok := data["records"].([]any)
			if !ok || len(rows) != 6 {
				t.Fatalf("list: %v", data)
			}
			data, ok = result(t, rs[6])["structuredContent"].(map[string]any)
			if !ok {
				t.Fatal(rs[6])
			}
			rows, ok = data["records"].([]any)
			if !ok || len(rows) != 1 {
				t.Fatalf("search: %v", data)
			}
			errorCode(t, rs[7], -32700)
		})
	}
	t.Run("stateless-and-mode-guards", func(t *testing.T) {
		meta := map[string]any{"_meta": map[string]any{"protocolVersion": "2026-07-28", "capabilities": map[string]any{}}}
		input := rpc(1, "server/discover", meta) + rpc(2, "tools/list", map[string]any{}) + rpc(3, "tools/list", meta) + rpc(4, "initialize", map[string]any{"protocolVersion": "2025-11-25"})
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, input, "mcp", "--mcp-revision", "current")
		if err != nil {
			t.Fatal(err, out)
		}
		rs := results(t, out)
		if len(rs) != 4 {
			t.Fatal(out)
		}
		if result(t, rs[0])["protocolVersion"] != "2026-07-28" {
			t.Fatal(rs[0])
		}
		errorCode(t, rs[1], -32002)
		if _, ok := result(t, rs[2])["tools"].([]any); !ok {
			t.Fatal(rs[2])
		}
		errorCode(t, rs[3], -32601)
	})
	t.Run("current-without-discovery", func(t *testing.T) {
		input := rpc(1, "tools/list", map[string]any{"_meta": map[string]any{"protocolVersion": "2026-07-28", "capabilities": map[string]any{}}})
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, input, "mcp", "--mcp-revision", "current")
		if err != nil {
			t.Fatal(err, out)
		}
		rs := results(t, out)
		if len(rs) != 1 || result(t, rs[0])["nextCursor"] != "2" {
			t.Fatal(out)
		}
	})
	t.Run("legacy-needs-notification", func(t *testing.T) {
		input := rpc(1, "initialize", map[string]any{"protocolVersion": "2025-11-25"}) + rpc(2, "tools/list", map[string]any{})
		input += "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n" + rpc(3, "tools/list", map[string]any{})
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, input, "mcp", "--mcp-revision", "legacy")
		if err != nil {
			t.Fatal(err, out)
		}
		rs := results(t, out)
		if len(rs) != 3 {
			t.Fatal(out)
		}
		if result(t, rs[0])["protocolVersion"] != "2025-11-25" {
			t.Fatal(rs[0])
		}
		errorCode(t, rs[1], -32002)
		if result(t, rs[2])["nextCursor"] != "2" {
			t.Fatal(rs[2])
		}
	})
	t.Run("legacy-refuses-discover", func(t *testing.T) {
		input := rpc(1, "server/discover", map[string]any{"_meta": map[string]any{"protocolVersion": "2026-07-28", "capabilities": map[string]any{}}})
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, input, "mcp", "--mcp-revision", "legacy")
		if err != nil {
			t.Fatal(err, out)
		}
		rs := results(t, out)
		if len(rs) != 1 {
			t.Fatal(out)
		}
		errorCode(t, rs[0], -32601)
	})
	t.Run("API-error", func(t *testing.T) {
		input := rpc(1, "initialize", map[string]any{"protocolVersion": "2025-11-25"}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n" + rpc(2, "tools/call", map[string]any{"name": "get_item", "arguments": map[string]any{"id": "a"}})
		out, err := invoke(t, bin, s.URL, t.TempDir(), "", input, "mcp")
		if err != nil {
			t.Fatal(err, out)
		}
		rs := results(t, out)
		if len(rs) != 2 || result(t, rs[1])["isError"] != true || !strings.Contains(out, "API status 401") {
			t.Fatal(out)
		}
	})
}

func TestHelpDiscovery(t *testing.T) {
	bin := build(t)
	commands := []string{"list", "get", "search", "count", "create", "sync", "mcp", "help"}
	out, err := invoke(t, bin, "", t.TempDir(), "", "", "--help")
	if err != nil {
		t.Fatal(err, out)
	}
	section := false
	found := []string{}
	for _, line := range strings.Split(out, "\n") {
		if line == "Available Commands:" {
			section = true
			continue
		}
		if section {
			if line == "" || !strings.HasPrefix(line, " ") {
				break
			}
			found = append(found, strings.Fields(line)[0])
		}
	}
	if !reflect.DeepEqual(found, commands) {
		t.Fatalf("commands %v, want %v: %s", found, commands, out)
	}
	for _, command := range commands {
		t.Run(command, func(t *testing.T) {
			out, err := invoke(t, bin, "", t.TempDir(), "", "", command, "--help")
			if err != nil {
				t.Fatal(err, out)
			}
			if !strings.HasPrefix(out, "Usage:\n  live-subject "+command+" [flags]\n\nFlags:\n") ||
				!strings.Contains(out, "  -h, --help   help for "+command+"\n") ||
				strings.Contains(out, " Commands:") {
				t.Fatal(out)
			}
			flag := map[string]string{"list": "--local", "search": "--query", "create": "--grade", "mcp": "--mcp-revision"}[command]
			if flag != "" && !strings.Contains(out, "      "+flag+" ") {
				t.Fatalf("missing %s: %s", flag, out)
			}
		})
	}
}
