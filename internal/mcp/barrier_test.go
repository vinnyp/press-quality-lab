package mcp

import (
	"context"
	"encoding/json"
	"testing"
	"time"
)

type deadlineWindow struct {
	client                       *Client
	expired, resultSeen, lateAck bool
}

func (*deadlineWindow) Open() error  { return nil }
func (*deadlineWindow) Close() error { return nil }
func (w *deadlineWindow) CloseContext(ctx context.Context) error {
	w.resultSeen = w.client.lastOutput.Kind == "result"
	<-ctx.Done()
	w.expired = true
	// An acknowledgement and the deadline can become ready together.
	if w.lateAck {
		return nil
	}
	return ctx.Err()
}

func TestResultBarrierDeadlineDiscardsAnswer(t *testing.T) {
	for _, row := range []struct {
		name    string
		lateAck bool
	}{{"deadline", false}, {"acknowledged_at_bound", true}} {
		t.Run(row.name, func(t *testing.T) {
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"synthetic-issued-session"}]}}`}})
			w := &deadlineWindow{client: c, lateAck: row.lateAck}
			a, err := c.Call("echo_result", json.RawMessage(`{}`), func(elapsed time.Duration) (Timing, error) {
				return Timing{Deadline: 50 * time.Millisecond, OverBudget: elapsed >= 50*time.Millisecond, AtCeiling: elapsed >= 50*time.Millisecond}, nil
			}, w)
			if err != nil {
				t.Fatal(err)
			}
			if !w.resultSeen {
				t.Fatal("barrier test did not receive the subject result")
			}
			if !w.expired || !a.Timeout || !a.Timing.OverBudget || len(a.Result) != 0 || a.Kind != "" {
				t.Fatalf("past-bound barrier returned subject result: timeout=%v kind=%q result=%s expired=%v", a.Timeout, a.Kind, a.Result, w.expired)
			}
			if !a.EndReason.Timeout || !a.EndReason.Ceiling {
				t.Fatalf("barrier bound lost its end reason: %+v", a.EndReason)
			}
		})
	}
}
