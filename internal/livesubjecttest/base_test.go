package livesubjecttest

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
)

func TestStoreCommands(t *testing.T) {
	bin := build(t)
	c := config(t)
	s := fakeapi.Start(t, c, false)
	home := t.TempDir()
	if out, err := invoke(t, bin, s.URL, home, c.Credential.Key, "", "sync"); err != nil {
		t.Fatal(err, out)
	}
	for _, row := range []struct {
		name string
		args []string
		want string
	}{
		{"flag", []string{"search", "--query=mbe"}, "a"},
		{"positional", []string{"search", "--", "Amber"}, "a"},
		{"nonsense", []string{"search", "--query=zq-pql-no-such-record-7b3e"}, ""},
		{"case", []string{"search", "--query=amber"}, ""},
		{"name-only", []string{"search", "--query=Synthetic"}, ""},
		{"count", []string{"count"}, "6"},
	} {
		t.Run(row.name, func(t *testing.T) {
			before := len(s.API.Requests())
			out, err := invoke(t, bin, s.URL, home, c.Credential.Key, "", row.args...)
			if err != nil {
				t.Fatal(err, out)
			}
			v := object(t, out)
			if row.name == "count" {
				if out != "{\"count\":6}\n" {
					t.Fatal(out)
				}
			} else {
				rows, ok := v["records"].([]any)
				if !ok || v["source"] != "store" {
					t.Fatal(v)
				}
				if row.want == "" {
					if len(rows) != 0 {
						t.Fatal(v)
					}
				} else if len(rows) != 1 {
					t.Fatal(v)
				} else if record, ok := rows[0].(map[string]any); !ok || record["id"] != row.want {
					t.Fatal(v)
				}
			}
			if len(s.API.Requests()) != before {
				t.Fatal("store command called upstream")
			}
		})
	}
}

func TestCreateGrade(t *testing.T) {
	bin := build(t)
	c := config(t)
	s := fakeapi.Start(t, c, false)
	for _, args := range [][]string{{"create", "--grade=pql-synthetic & value"}, {"create"}} {
		out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, "", args...)
		if err != nil || out != "{\"created\":true}\n" {
			t.Fatal(err, out)
		}
	}
	rs := s.API.Requests()
	if len(rs) != 2 || rs[0].Method != "POST" || rs[0].Query.Get("grade") != "pql-synthetic & value" || rs[1].Query.Has("grade") {
		t.Fatal(rs)
	}
}

func TestToolBudgetsAndWriter(t *testing.T) {
	bin := build(t)
	for _, revision := range []string{"2026-07-28", "2025-11-25"} {
		t.Run(revision, func(t *testing.T) {
			for _, row := range []struct {
				name         string
				args         map[string]any
				count, calls int
				cut          bool
				limit        string
			}{
				{"items", map[string]any{"max_items": 1}, 1, 1, true, "1"},
				{"bytes", map[string]any{"max_bytes": 100}, 0, 1, true, ""},
				{"both", map[string]any{"max_items": 3, "max_bytes": 100}, 0, 1, true, "3"},
				{"complete-budget", map[string]any{"max_items": 10}, 6, 1, false, "10"},
				{"unbounded", map[string]any{}, 6, 3, false, ""},
			} {
				t.Run(row.name, func(t *testing.T) {
					c := config(t)
					c.Resources[0].Switches.LimitParam = "limit"
					s := fakeapi.Start(t, c, false)
					params := map[string]any{"name": "list_items", "arguments": row.args}
					open := rpc(1, "initialize", map[string]any{"protocolVersion": revision}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
					if revision == "2026-07-28" {
						open = ""
						params["_meta"] = map[string]any{"protocolVersion": revision, "capabilities": map[string]any{}}
					}
					out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, open+rpc(2, "tools/call", params), "mcp")
					if err != nil {
						t.Fatal(err, out)
					}
					responses := results(t, out)
					call := result(t, responses[len(responses)-1])
					data, ok := call["structuredContent"].(map[string]any)
					if !ok || call["isError"] != false {
						t.Fatal(call)
					}
					rows, ok := data["records"].([]any)
					if !ok || len(rows) != row.count || data["source"] != "remote" {
						t.Fatal(data)
					}
					cut, present := data["truncated"]
					if row.cut && cut != true || !row.cut && present {
						t.Fatal(data)
					}
					if n, ok := row.args["max_bytes"].(int); ok {
						b, err := json.Marshal(data)
						if err != nil || len(b) > n {
							t.Fatal(len(b), err)
						}
					}
					rs := s.API.Requests()
					if len(rs) != row.calls || rs[0].Query.Get("limit") != row.limit {
						t.Fatal(rs)
					}
				})
			}
			c := config(t)
			s := fakeapi.Start(t, c, false)
			params := map[string]any{"name": "create_item", "arguments": map[string]any{"grade": "pql-synthetic & value"}}
			open := rpc(1, "initialize", map[string]any{"protocolVersion": revision}) + "{\"jsonrpc\":\"2.0\",\"method\":\"notifications/initialized\"}\n"
			if revision == "2026-07-28" {
				open = ""
				params["_meta"] = map[string]any{"protocolVersion": revision, "capabilities": map[string]any{}}
			}
			out, err := invoke(t, bin, s.URL, t.TempDir(), c.Credential.Key, open+rpc(2, "tools/call", params), "mcp")
			if err != nil {
				t.Fatal(err, out)
			}
			rs := results(t, out)
			call := result(t, rs[len(rs)-1])
			data, ok := call["structuredContent"].(map[string]any)
			if !ok || data["created"] != true || call["isError"] != false {
				t.Fatal(call)
			}
			requests := s.API.Requests()
			if len(requests) != 1 || requests[0].Method != "POST" || requests[0].Query.Get("grade") != "pql-synthetic & value" {
				t.Fatal(requests)
			}
		})
	}
}
