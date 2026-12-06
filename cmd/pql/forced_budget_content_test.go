package main

import (
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"testing"
)

func TestForcedBudgetContent(t *testing.T) {
	for _, row := range []struct{ name, result, want string }{
		{"JoinedText", `{"content":[{"type":"text","text":"[1,"},{"type":"image","data":"ignored"},{"type":"text","text":"2,3]"}]}`, `[1,2,3]`},
		{"UTF8", `{"content":[{"type":"text","text":"é"},{"type":"text","text":"字"}]}`, "é字"},
		{"CanonicalStructured", `{"structuredContent":{"z":1,"a":[1,2,3]},"content":[{"type":"text","text":"ignored"}]}`, `{"a":[1,2,3],"z":1}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			got := mcpObserved(mcp.Answer{Kind: "result", Result: []byte(row.result)})
			if string(got.Live.MCP.Content) != row.want {
				t.Fatalf("%q", got.Live.MCP.Content)
			}
		})
	}
}
