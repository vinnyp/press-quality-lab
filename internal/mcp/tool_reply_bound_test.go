package mcp

import (
	"strings"
	"testing"
	"time"
)

// replyOfLength builds one tools/call reply line, without its newline, of
// exactly n bytes.
func replyOfLength(n int) string {
	const head = `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"`
	const tail = `"}]}}`
	return head + strings.Repeat("x", n-len(head)-len(tail)) + tail
}

// Steering reads a tools/call reply up to ToolReplyBound; one byte more is cut.
func TestToolReplyBoundReadsToSixteenMiB(t *testing.T) {
	for _, row := range []struct {
		name string
		size int
		cut  bool
	}{
		{"JustOverMessageBound", MessageBound + 1, false},
		{"AtBound", ToolReplyBound, false},
		{"PastBound", ToolReplyBound + 1, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", replyOfLength(row.size)}})
			c.options.ToolReplyBound = ToolReplyBound
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Cut != row.cut || a.Faulted {
				t.Fatalf("size %d: kind %q cut %v faulted %v err %v", row.size, a.Kind, a.Cut, a.Faulted, err)
			}
			if !row.cut && (a.Kind != "result" || len(a.Message) != row.size) {
				t.Fatalf("size %d: kind %q message bytes %d", row.size, a.Kind, len(a.Message))
			}
			if row.cut && len(a.Message) != ToolReplyBound {
				t.Fatalf("cut kept %d bytes, want %d", len(a.Message), ToolReplyBound)
			}
			if len(a.Stdout) > MessageBound {
				t.Fatalf("stdout evidence kept %d bytes, past its own bound", len(a.Stdout))
			}
		})
	}
}

// Without the option, conformance's QL48 cut at MessageBound stays, and the
// bound applies to a tools/call only when the option is set.
func TestToolReplyBoundOffKeepsQL48Cut(t *testing.T) {
	for _, row := range []struct {
		name string
		size int
		cut  bool
	}{
		{"AtMessageBound", MessageBound, false},
		{"PastMessageBound", MessageBound + 1, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", replyOfLength(row.size)}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Cut != row.cut {
				t.Fatalf("size %d: kind %q cut %v err %v", row.size, a.Kind, a.Cut, err)
			}
			if row.cut && len(a.Message) != MessageBound {
				t.Fatalf("cut kept %d bytes", len(a.Message))
			}
		})
	}
}

// The wider bound is for a call's reply only; a listing exchange keeps QL48's.
func TestToolReplyBoundIgnoredOutsideCalls(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{{"tools/list", "2026-07-28", replyOfLength(MessageBound + 1)}})
	c.options.ToolReplyBound = ToolReplyBound
	a, err := c.exchange("tools/list", map[string]any{}, time.Now(), c.options.Budget)
	if err != nil || !a.Cut {
		t.Fatalf("listing reply past MessageBound: cut %v err %v", a.Cut, err)
	}
}
