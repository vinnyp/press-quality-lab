package mcp

import (
	"strings"
	"testing"
	"time"
)

func TestEvidenceKeepsAnswer(t *testing.T) {
	reply := "first fault\nsecond fault\n" + `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"supplied","data":{"detail":7}}}`
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if err != nil || a.Kind != "rpc_error" || !a.Faulted || !strings.Contains(string(a.Message), `"data":{"detail":7}`) || string(a.FaultLine) != "first fault" || a.ErrorMessage != "supplied" || string(a.Error) != `{"code":-32602,"message":"supplied","data":{"detail":7}}` {
		t.Fatalf("answer lost evidence: %+v %v", a, err)
	}
}

func TestExactRPCReading(t *testing.T) {
	for _, row := range []struct {
		name, prefix string
		fault        bool
	}{
		{"NumericID", `{"jsonrpc":"2.0","id":1.0,"result":{}}`, false},
		{"NullID", `{"jsonrpc":"2.0","id":null,"result":{}}`, true},
		{"WrongID", `{"jsonrpc":"2.0","id":9,"result":{}}`, true},
		{"Case", `{"JSONRPC":"2.0","id":1,"result":{}}`, true},
		{"Duplicate", `{"jsonrpc":"2.0","id":1,"id":1,"result":{}}`, true},
		{"UTF8", "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"text\":\"\xff\"}}", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			reply := row.prefix
			if row.fault {
				reply += "\n" + `{"jsonrpc":"2.0","id":1,"result":{"supplied":true}}`
			}
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Kind != "result" || a.Faulted != row.fault || c.ended {
				t.Fatalf("RPC evidence %+v %v", a, err)
			}
		})
	}
}

func TestRawInvocationOutput(t *testing.T) {
	reply := `{"jsonrpc":"2.0","method":"notifications/message","params":{"supplied":"visible"}}` + "\nnoise\n" + `{"jsonrpc":"2.0","id":1,"result":{}}` + "\n"
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", strings.TrimSuffix(reply, "\n")}})
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	raw := a.Stdout
	if err != nil || string(raw) != reply {
		t.Fatalf("raw stream missing: %+v %v", a, err)
	}
}

func TestOversizedNotification(t *testing.T) {
	reply := `{"jsonrpc":"2.0","method":"notifications/message","params":{"supplied":"` + strings.Repeat("x", 1048576) + `"}}` + "\n" + `{"jsonrpc":"2.0","id":1,"result":{"supplied":true}}`
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if err != nil || a.Kind != "result" || a.Cut || string(a.Result) != `{"supplied":true}` {
		t.Fatalf("notification became answer: kind %s cut %v %v", a.Kind, a.Cut, err)
	}
}
