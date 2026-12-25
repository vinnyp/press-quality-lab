package main

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"testing"
)

func TestMCPObservedRows(t *testing.T) {
	raw := []byte(`{"content":[{"type":"text","text":"1"},{"type":"text","text":"2"}],"structuredContent":[]}`)
	run := mcpObserved(mcp.Answer{Kind: "result", Result: raw})
	if run.Live == nil || run.Live.MCP == nil {
		t.Fatal("missing MCP facts")
	}
	n, status := decide.CountToolRows(run.Live.MCP.Result, run.Live.MCP.Cut, subject.RowLocation{Source: "text", Format: "ndjson"})
	if n != 2 || status != "" {
		t.Fatalf("text source lost: %d %s", n, status)
	}
	n, status = decide.CountToolRows(run.Live.MCP.Result, run.Live.MCP.Cut, subject.RowLocation{Source: "structured", Format: "json"})
	if n != 0 || status != "" {
		t.Fatalf("structured source lost: %d %s", n, status)
	}
}
