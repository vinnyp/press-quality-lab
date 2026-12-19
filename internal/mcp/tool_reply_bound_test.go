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

// padLine builds one line of exactly n bytes: head, filler "x"s, tail.
func padLine(n int, head, tail string) string {
	return head + strings.Repeat("x", n-len(head)-len(tail)) + tail
}

// The wider bound reads the reply, not every line of a call's exchange. Any
// other line over MessageBound is handled as before the option existed, so the
// outcome with the option on equals the outcome with it off.
func TestToolReplyBoundOnlyWidensTheReply(t *testing.T) {
	good := replyOfLength(100)
	notification := `{"jsonrpc":"2.0","method":"notifications/x","params":{"p":"`
	request := `{"jsonrpc":"2.0","id":"s1","method":"sampling/x","params":{"p":"`
	sameIDRequest := `{"jsonrpc":"2.0","id":1,"method":"sampling/x","params":{"p":"`
	methodAndResult := `{"jsonrpc":"2.0","id":1,"method":"m","result":{"content":[{"type":"text","text":"`
	// A prefix of exactly MessageBound bytes that ends inside the method value.
	straddleHead := `{"jsonrpc":"2.0","id":1,"p":"`
	straddleKey := `","method":"`
	straddle := straddleHead + strings.Repeat("x", MessageBound-len(straddleHead)-len(straddleKey)-3) + straddleKey + `sampling/x","q":"`
	straddle = padLine(ToolReplyBound+1, straddle, `"}`)
	// A prefix of exactly MessageBound bytes that ends inside the id value "12".
	idHead := `{"jsonrpc":"2.0","result":"`
	idKey := `","id":1`
	halfID := idHead + strings.Repeat("x", MessageBound-len(idHead)-len(idKey)) + idKey + `2,"q":"`
	halfID = padLine(ToolReplyBound+1, halfID, `"}`)
	for _, row := range []struct {
		name  string
		lines string
		cut   bool
		kept  int
	}{
		{"SameIDRequestOverSixteenMiBMethodInsideBound", padLine(ToolReplyBound+1, sameIDRequest, `"}}`) + "\n" + good, false, 0},
		{"SameIDRequestOverSixteenMiBMethodStraddlesBound", straddle + "\n" + good, false, 0},
		{"NeitherResultNorErrorOverMessageBound", padLine(MessageBound+1, `{"jsonrpc":"2.0","id":1,"params":{"p":"`, `"}}`), true, MessageBound},
		{"BothResultAndErrorOverMessageBound", padLine(MessageBound+1, `{"jsonrpc":"2.0","id":1,"result":{"a":"`, `"},"error":{"code":1,"message":"m"}}`), true, MessageBound},
		{"WrongVersionReplyOverMessageBound", padLine(MessageBound+1, `{"jsonrpc":"1.0","id":1,"result":{"content":[{"type":"text","text":"`, `"}]}}`), true, MessageBound},
		{"IDCutInHalfAtMessageBound", halfID, true, MessageBound},
		{"MalformedLineStartingWithTheCallsID", padLine(2*MessageBound, `{"jsonrpc":"2.0","id":1,"result":"`, `]`), true, MessageBound},
		{"NotificationOverMessageBound", padLine(MessageBound+1, notification, `"}}`) + "\n" + good, false, 0},
		{"ServerRequestOverMessageBound", padLine(MessageBound+1, request, `"}}`) + "\n" + good, false, 0},
		{"RequestWithTheCallsIDOverMessageBound", padLine(MessageBound+1, sameIDRequest, `"}}`) + "\n" + good, false, 0},
		{"NotificationOverSixteenMiB", padLine(ToolReplyBound+1, notification, `"}}`) + "\n" + good, false, 0},
		{"MethodAndResultOverMessageBound", padLine(MessageBound+1, methodAndResult, `"}]}}`) + "\n" + good, false, 0},
		{"GarbageOverMessageBound", padLine(2*MessageBound, `[`, `]`), true, MessageBound},
		{"OtherIDResponseOverMessageBound", padLine(2*MessageBound, `{"jsonrpc":"2.0","id":9,"result":{"content":[{"type":"text","text":"`, `"}]}}`), true, MessageBound},
		{"ResponseWithIDLastOverSixteenMiB", padLine(ToolReplyBound+1, `{"jsonrpc":"2.0","result":{"content":[{"type":"text","text":"`, `"}]},"id":1}`), true, MessageBound},
	} {
		t.Run(row.name, func(t *testing.T) {
			var answers [2]Answer
			for i, widen := range []bool{false, true} {
				c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", row.lines}})
				if widen {
					c.options.ToolReplyBound = ToolReplyBound
				}
				a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
				if err != nil || a.Cut != row.cut || (!row.cut && a.Kind != "result") {
					t.Fatalf("widen %v: kind %q cut %v message bytes %d err %v", widen, a.Kind, a.Cut, len(a.Message), err)
				}
				if row.cut && len(a.Message) != row.kept {
					t.Fatalf("widen %v: kept %d bytes, want %d", widen, len(a.Message), row.kept)
				}
				answers[i] = a
			}
			if answers[0].Kind != answers[1].Kind || answers[0].Cut != answers[1].Cut || answers[0].Faulted != answers[1].Faulted || len(answers[0].Message) != len(answers[1].Message) {
				t.Fatalf("option changed the outcome for a non-reply line: off %q/cut %v/faulted %v/%d on %q/cut %v/faulted %v/%d",
					answers[0].Kind, answers[0].Cut, answers[0].Faulted, len(answers[0].Message), answers[1].Kind, answers[1].Cut, answers[1].Faulted, len(answers[1].Message))
			}
		})
	}
}

// A reply whose matching id comes before an over-1-MiB key is read whole: the
// raw member scan uses the bound the line was read under.
func TestToolReplyBoundReadsReplyWithLongKey(t *testing.T) {
	longKey := strings.Repeat("k", MessageBound+10)
	line := `{"jsonrpc":"2.0","id":1,"` + longKey + `":1,"result":{"content":[{"type":"text","text":"ok"}]}}`
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", line}})
	c.options.ToolReplyBound = ToolReplyBound
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if err != nil || a.Kind != "result" || a.Faulted || a.Cut {
		t.Fatalf("kind %q faulted %v cut %v err %v", a.Kind, a.Faulted, a.Cut, err)
	}
	if string(a.Result) != `{"content":[{"type":"text","text":"ok"}]}` {
		t.Fatalf("result = %.80s", a.Result)
	}
}
