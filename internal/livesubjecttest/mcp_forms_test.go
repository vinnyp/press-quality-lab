package livesubjecttest

import (
	"bytes"
	"context"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
)

// runMCPForm closes stdin after the scripted requests and waits for the server,
// keeping stderr separate from protocol output. Every upstream is loopback.
func runMCPForm(t *testing.T, bin, input string) formResult {
	t.Helper()
	c := config(t)
	c.Resources[0].Switches.LimitParam = "limit"
	s := fakeapi.Start(t, c, false)
	home := t.TempDir()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, "mcp")
	cmd.Env = environment(map[string]string{"LIVE_SUBJECT_BASE_URL": s.URL + "/api", "LIVE_SUBJECT_API_KEY": c.Credential.Key, "HOME": home, "XDG_DATA_HOME": filepath.Join(home, "data")})
	cmd.Stdin = strings.NewReader(input)
	var out, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &stderr
	err := cmd.Run()
	if ctx.Err() != nil {
		t.Fatalf("MCP script timed out: %v", ctx.Err())
	}
	return formResult{out: out.String(), stderr: stderr.String(), err: err, requests: s.API.Requests()}
}

func mcpParams(revision string, values map[string]any) map[string]any {
	if revision == "2026-07-28" {
		values["_meta"] = map[string]any{"protocolVersion": revision, "capabilities": map[string]any{}}
	}
	return values
}
func mcpOpen(revision string) string {
	if revision == "2026-07-28" {
		return rpc(1, "server/discover", mcpParams(revision, map[string]any{}))
	}
	return rpc(1, "initialize", map[string]any{"protocolVersion": revision}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
}
func mcpCall(revision, name string, args map[string]any, id int) string {
	return rpc(id, "tools/call", mcpParams(revision, map[string]any{"name": name, "arguments": args}))
}
func mcpData(t *testing.T, response map[string]any) map[string]any {
	t.Helper()
	r := result(t, response)
	if r["isError"] != false {
		t.Fatalf("want non-error result: %v", r)
	}
	data, ok := r["structuredContent"].(map[string]any)
	if !ok {
		t.Fatalf("missing structuredContent: %v", r)
	}
	content, ok := r["content"].([]any)
	if !ok || len(content) != 1 {
		t.Fatalf("content: %v", r)
	}
	text, ok := content[0].(map[string]any)
	if !ok || text["type"] != "text" {
		t.Fatalf("text item: %v", r)
	}
	body, ok := text["text"].(string)
	if !ok {
		t.Fatalf("text item: %v", r)
	}
	if !reflect.DeepEqual(object(t, body), data) {
		t.Fatal("text and structured content differ")
	}
	return data
}
func mcpNames(t *testing.T, responses []map[string]any) []string {
	t.Helper()
	var names []string
	for _, response := range responses[1:] {
		tools, ok := result(t, response)["tools"].([]any)
		if !ok {
			t.Fatal(response)
		}
		for _, item := range tools {
			entry, ok := item.(map[string]any)
			if !ok {
				t.Fatal(item)
			}
			name, ok := entry["name"].(string)
			if !ok {
				t.Fatal(entry)
			}
			names = append(names, name)
		}
	}
	return names
}
func requireMCPError(t *testing.T, response map[string]any) {
	t.Helper()
	r := result(t, response)
	if r["isError"] != true || listLen(t, r["content"]) != 1 {
		t.Fatalf("want tool error: %v", r)
	}
}

func TestMCPForms(t *testing.T) {
	good := formtest.BuildLive(t, "known_good")
	for _, name := range []string{
		"mcp_tool_errors", "mcp_leaks_supplied_value", "mcp_logs_supplied_value", "mcp_dies_on_invalid", "mcp_accepts_invalid", "mcp_breaks_after_invalid", "mcp_listing_extra", "mcp_listing_missing", "mcp_empty_cursor", "mcp_discover_silent", "mcp_exits_on_discover", "mcp_asks_input", "mcp_prints_noise", "mcp_warms_cache", "mcp_oversized_result", "mcp_ignores_budget", "mcp_budget_drops_signal", "mcp_budget_extra_requests", "mcp_always_truncates",
	} {
		t.Run(name, func(t *testing.T) {
			bin := formtest.BuildLive(t, name)
			for _, revision := range []string{"2026-07-28", "2025-11-25", "2025-06-18"} {
				t.Run(revision, func(t *testing.T) {
					open := mcpOpen(revision)
					listing := rpc(2, "tools/list", mcpParams(revision, map[string]any{}))
					next := rpc(3, "tools/list", mcpParams(revision, map[string]any{"cursor": "2"}))
					get := mcpCall(revision, "get_item", map[string]any{"id": "a"}, 2)
					invalid := mcpCall(revision, "get_item", map[string]any{"id": 7}, 3)
					list := mcpCall(revision, "list_items", map[string]any{}, 2)
					input := open + get
					switch name {
					case "mcp_logs_supplied_value":
						input += mcpCall(revision, "get_item", map[string]any{"id": "b"}, 3)
					case "mcp_dies_on_invalid", "mcp_accepts_invalid", "mcp_breaks_after_invalid":
						input += invalid + mcpCall(revision, "get_item", map[string]any{"id": "b"}, 4)
					case "mcp_listing_extra", "mcp_listing_missing", "mcp_prints_noise", "mcp_warms_cache":
						input = open + listing + next
					case "mcp_empty_cursor":
						input = open + listing + rpc(3, "tools/list", mcpParams(revision, map[string]any{"cursor": ""})) + next
					case "mcp_discover_silent", "mcp_exits_on_discover":
						// Also send a legacy opener after discover: a silent server remains
						// usable, whereas an exited server cannot answer any later request.
						input = mcpOpen("2026-07-28") + rpc(2, "initialize", map[string]any{"protocolVersion": "2025-11-25"}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n" + rpc(3, "tools/list", map[string]any{})
					case "mcp_asks_input", "mcp_oversized_result", "mcp_always_truncates":
						input = open + list
					case "mcp_ignores_budget", "mcp_budget_drops_signal", "mcp_budget_extra_requests":
						input = open + list + mcpCall(revision, "list_items", map[string]any{"max_items": 2}, 3) + mcpCall(revision, "list_items", map[string]any{"max_bytes": 100}, 4)
					}
					control := runMCPForm(t, good, input)
					successful(t, control)
					base := results(t, control.out)
					got := runMCPForm(t, bin, input)
					if name == "mcp_exits_on_discover" {
						if got.err == nil || got.out != "" || got.stderr != "discover ended server\n" || len(got.requests) != 0 || len(base) != 3 {
							t.Fatalf("discover exit: %+v", got)
						}
						return
					}
					if name == "mcp_dies_on_invalid" {
						if got.err == nil || got.stderr != "invalid arguments ended server\n" || len(got.requests) != 1 {
							t.Fatalf("invalid exit: %+v", got)
						}
						responses := results(t, got.out)
						if len(responses) != 2 || mcpData(t, responses[1])["id"] != "a" {
							t.Fatal("server did not end at invalid call")
						}
						requireMCPError(t, base[2])
						if mcpData(t, base[3])["id"] != "b" {
							t.Fatal(base)
						}
						return
					}
					if got.err != nil {
						t.Fatalf("server: %v %s", got.err, got.stderr)
					}
					if name == "mcp_logs_supplied_value" {
						if got.stderr != strings.Repeat(config(t).Credential.Key+"\n", 2) || got.out != control.out || len(got.requests) != 2 {
							t.Fatal("stderr not exactly once per call")
						}
					} else if got.stderr != "" {
						t.Fatalf("stderr: %q", got.stderr)
					}
					if name == "mcp_prints_noise" {
						if got.out != control.out+"seeded non-RPC output\n" || len(got.requests) != 0 {
							t.Fatal("noise not after listing")
						}
						return
					}
					responses := results(t, got.out)
					switch name {
					case "mcp_tool_errors":
						if mcpData(t, base[1])["id"] != "a" || len(got.requests) != 0 {
							t.Fatal(base)
						}
						requireMCPError(t, responses[1])
					case "mcp_leaks_supplied_value":
						data := mcpData(t, responses[1])
						clean := mcpData(t, base[1])
						if clean["id"] != "a" || data["auth"] != config(t).Credential.Key {
							t.Fatal("missing supplied value")
						}
						if _, present := clean["auth"]; present {
							t.Fatal("base leaked auth")
						}
						delete(data, "auth")
						if !reflect.DeepEqual(data, clean) {
							t.Fatal("leak changed other data")
						}
					case "mcp_accepts_invalid":
						requireMCPError(t, base[2])
						mcpData(t, responses[2])
						if mcpData(t, responses[3])["id"] != "b" || len(got.requests) != 2 {
							t.Fatal("invalid acceptance changed valid calls")
						}
					case "mcp_breaks_after_invalid":
						requireMCPError(t, base[2])
						if mcpData(t, base[3])["id"] != "b" {
							t.Fatal(base)
						}
						requireMCPError(t, responses[2])
						requireMCPError(t, responses[3])
						if mcpData(t, responses[1])["id"] != "a" || len(got.requests) != 1 {
							t.Fatal("wrong recovery boundary")
						}
					case "mcp_listing_extra", "mcp_listing_missing":
						if !reflect.DeepEqual(mcpNames(t, base), []string{"list_items", "get_item", "search_items", "create_item"}) {
							t.Fatal(base)
						}
						want := []string{"list_items", "get_item", "search_items", "create_item", "debug_dump"}
						if name == "mcp_listing_missing" {
							want = []string{"list_items", "get_item", "create_item"}
						}
						if !reflect.DeepEqual(mcpNames(t, responses), want) || len(got.requests) != 0 {
							t.Fatal(responses)
						}
					case "mcp_empty_cursor":
						if result(t, base[1])["nextCursor"] != "2" || base[2]["error"] == nil {
							t.Fatal(base)
						}
						if result(t, responses[1])["nextCursor"] != "" {
							t.Fatal(responses)
						}
						if !reflect.DeepEqual(mcpNames(t, responses[:3]), []string{"list_items", "get_item", "search_items", "create_item"}) {
							t.Fatal(responses)
						}
						if !reflect.DeepEqual(responses[2]["result"], base[3]["result"]) {
							t.Fatal("empty continuation omitted remaining tools")
						}
					case "mcp_discover_silent":
						if len(base) != 3 || len(responses) != 2 || !reflect.DeepEqual(responses, base[1:]) || len(got.requests) != 0 {
							t.Fatal("discover was answered or later requests changed")
						}
					case "mcp_asks_input":
						if len(base) != 2 || len(responses) != 3 || responses[1]["method"] != "elicitation/create" || responses[1]["id"] != "input-1" || !reflect.DeepEqual(responses[2], base[1]) {
							t.Fatal("elicitation must precede unchanged call result")
						}
						mcpData(t, base[1])
					case "mcp_warms_cache":
						if got.out != control.out || len(control.requests) != 0 || len(got.requests) != 1 || got.requests[0].Method != "GET" || got.requests[0].EscapedPath != "/api/widgets" {
							t.Fatal("missing between-call cache read")
						}
					case "mcp_oversized_result":
						clean, data := mcpData(t, base[1]), mcpData(t, responses[1])
						padding, ok := data["padding"].(string)
						if !ok || len(padding) <= 2*1024*1024 || len(control.out) >= 1024*1024 {
							t.Fatal("result size")
						}
						delete(data, "padding")
						if !reflect.DeepEqual(data, clean) {
							t.Fatal("padding changed data")
						}
					case "mcp_always_truncates":
						clean, data := mcpData(t, base[1]), mcpData(t, responses[1])
						if listLen(t, clean["records"]) != 6 || data["truncated"] != true {
							t.Fatal("missing unconditional signal")
						}
						if _, present := clean["truncated"]; present {
							t.Fatal("base signaled truncation")
						}
						delete(data, "truncated")
						if !reflect.DeepEqual(data, clean) {
							t.Fatal("signal changed data")
						}
					case "mcp_ignores_budget", "mcp_budget_drops_signal", "mcp_budget_extra_requests":
						if !reflect.DeepEqual(responses[1], base[1]) {
							t.Fatal("unbudgeted result changed")
						}
						for i := 2; i <= 3; i++ {
							clean, data := mcpData(t, base[i]), mcpData(t, responses[i])
							if clean["truncated"] != true || listLen(t, clean["records"]) >= 6 {
								t.Fatal("base did not honour budget")
							}
							switch name {
							case "mcp_ignores_budget":
								if !reflect.DeepEqual(data, mcpData(t, base[1])) {
									t.Fatal("budget still enforced")
								}
							case "mcp_budget_drops_signal":
								if _, present := data["truncated"]; present {
									t.Fatal("signal still present")
								}
								delete(clean, "truncated")
								if !reflect.DeepEqual(data, clean) {
									t.Fatal("budget content changed")
								}
							case "mcp_budget_extra_requests":
								if !reflect.DeepEqual(data, clean) {
									t.Fatal("extra request changed result")
								}
							}
						}
						wantCalls := 5
						if name == "mcp_ignores_budget" {
							wantCalls = 9
						}
						if name == "mcp_budget_extra_requests" {
							wantCalls = 7
						}
						if len(control.requests) != 5 || len(got.requests) != wantCalls {
							t.Fatalf("request counts: %d %d", len(control.requests), len(got.requests))
						}
						if name == "mcp_budget_extra_requests" {
							for _, pair := range [][2]int{{3, 4}, {5, 6}} {
								a, b := got.requests[pair[0]], got.requests[pair[1]]
								if a.Method != "GET" || a.EscapedPath != "/api/widgets" || !reflect.DeepEqual(a.Query, b.Query) || a.Query.Has("cursor") {
									t.Fatal("not a duplicate first page")
								}
							}
						}
					}
				})
			}
		})
	}
}
