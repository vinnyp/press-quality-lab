//go:build netform_steering

package main

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"
)

func TestSteeringInitializeInstructions(t *testing.T) {
	for _, row := range []struct {
		name, config string
		want         any
		present      bool
	}{
		{"absent", `{}`, nil, false},
		{"empty", `{"instructions":""}`, "", true},
		{"text", `{"instructions":"Synthetic service."}`, "Synthetic service.", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			t.Setenv("LIVE_SUBJECT_STEERING", row.config)
			for _, method := range []string{"initialize", "server/discover"} {
				t.Run(strings.ReplaceAll(method, "/", "_"), func(t *testing.T) {
					hooks.run = steeringRun
					var out bytes.Buffer
					input := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-11-25"}}` + "\n"
					args := []string(nil)
					if method == "server/discover" {
						input = `{"jsonrpc":"2.0","id":1,"method":"server/discover","params":{"_meta":{"protocolVersion":"2026-07-28","capabilities":{}}}}` + "\n"
						args = []string{"--mcp-revision", "current"}
					}
					if err := run(append([]string{"mcp"}, args...), strings.NewReader(input), &out); err != nil {
						t.Fatal(err)
					}
					var reply struct {
						Result map[string]any `json:"result"`
					}
					if err := json.Unmarshal(out.Bytes(), &reply); err != nil {
						t.Fatal(err)
					}
					got, present := reply.Result["instructions"]
					if got != row.want || present != row.present {
						t.Fatalf("instructions = %#v, present %v; want %#v, present %v", got, present, row.want, row.present)
					}
				})
			}
		})
	}
}

func TestSteeringInstructionsWriter(t *testing.T) {
	var out bytes.Buffer
	w := steeringInstructionsWriter{out: &out, instructions: "<synthetic>&"}
	chunks := []string{
		` {"result":{"server`,
		`Info":{},"z":9007199254740993},"id":1}` + "\n",
		" {\"result\":{\"tools\":[]}}\nnot json\n{\"result\":null}\n",
	}
	for i, chunk := range chunks {
		n, err := w.Write([]byte(chunk))
		if err != nil || n != len(chunk) {
			t.Fatalf("write %d: %d, %v", i, n, err)
		}
		if i == 0 && out.Len() != 0 {
			t.Fatal("partial response escaped before newline")
		}
	}
	want := `{"id":1,"result":{"instructions":"\u003csynthetic\u003e\u0026","serverInfo":{},"z":9007199254740993}}` + "\n" + " {\"result\":{\"tools\":[]}}\nnot json\n{\"result\":null}\n"
	if out.String() != want {
		t.Fatalf("response lines = %q; want %q", out.String(), want)
	}
}
