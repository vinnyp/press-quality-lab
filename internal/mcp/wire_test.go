package mcp

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type wireStep struct{ method, revision, reply string }

// Pipes let the tests assert literal protocol envelopes without starting a
// second server implementation. Process behaviour uses the synthetic forms.
func wire(t *testing.T, revision string, steps []wireStep) *Client {
	t.Helper()
	return wirePeer(t, revision, steps, false)
}

func wirePeer(t *testing.T, revision string, steps []wireStep, rejected bool) *Client {
	t.Helper()
	reqR, reqW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	c := &Client{options: Options{Revision: revision, Budget: budget(unconfined.Budget{Duration: 30 * time.Second}, nil)}, input: reqW, output: outR, reader: bufio.NewReader(outR), revision: revision}
	go func() {
		var peerErr error
		defer func() { finishWirePeer(done, peerErr, outW) }()
		dec := json.NewDecoder(reqR)
		for i, step := range steps {
			var req struct {
				Version string `json:"jsonrpc"`
				Method  string `json:"method"`
				ID      *int   `json:"id"`
				Params  struct {
					Version string `json:"protocolVersion"`
					Meta    struct {
						Version      string         `json:"protocolVersion"`
						Capabilities map[string]any `json:"capabilities"`
					} `json:"_meta"`
				} `json:"params"`
			}
			if err := dec.Decode(&req); err != nil {
				peerErr = err
				return
			}
			if req.Version != "2.0" || req.Method != step.method {
				peerErr = fmt.Errorf("step %d envelope %+v", i, req)
				return
			}
			if step.method == "notifications/initialized" {
				if req.ID != nil {
					peerErr = fmt.Errorf("notification has id")
					return
				}
			} else if req.ID == nil || *req.ID != i+1 {
				peerErr = fmt.Errorf("step %d id %+v", i, req.ID)
				return
			}
			if step.revision == "2026-07-28" {
				if req.Params.Meta.Version != step.revision || req.Params.Meta.Capabilities == nil {
					peerErr = fmt.Errorf("stateless metadata absent")
					return
				}
			} else if req.Params.Version != step.revision || req.Params.Meta.Version != "" {
				peerErr = fmt.Errorf("wrong revision %+v", req.Params)
				return
			}
			if step.reply != "" {
				if _, err := io.WriteString(outW, step.reply+"\n"); err != nil {
					peerErr = err
					return
				}
			}
		}
		peerErr = nil
	}()
	t.Cleanup(func() {
		if err := reqW.Close(); err != nil {
			t.Error(err)
		}
		if err := outR.Close(); err != nil {
			t.Error(err)
		}
		peerErr := <-done
		if (peerErr != nil) != rejected {
			t.Errorf("peer rejection %v: %v", rejected, peerErr)
		}
		if err := outW.Close(); err != nil && !errors.Is(err, os.ErrClosed) {
			t.Error(err)
		}
		if err := reqR.Close(); err != nil {
			t.Error(err)
		}
	})
	return c
}
func TestOpeningRules(t *testing.T) {
	for _, row := range []struct {
		name, declared, reply, want string
		fallback                    bool
	}{
		{"Unsupported", "", `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"unsupported"}}`, "result", true},
		{"MissingVersion", "", `{"jsonrpc":"2.0","id":1,"result":{"capabilities":{}}}`, "result", true},
		{"SupportedArray", "", `{"jsonrpc":"2.0","id":1,"result":{"supportedVersions":["2026-07-28"]}}`, "result", false},
		{"PinnedCurrent", "2026-07-28", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-11-25"}}`, "protocol_fault", false},
		{"PinnedLegacy", "2025-11-25", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2025-06-18"}}`, "protocol_fault", false},
		{"UnknownLegacy", "2025-11-25", `{"jsonrpc":"2.0","id":1,"result":{"protocolVersion":"2099-01-01"}}`, "protocol_fault", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			method, revision := "server/discover", "2026-07-28"
			if row.declared == "2025-11-25" {
				method, revision = "initialize", row.declared
			}
			steps := []wireStep{{method, revision, row.reply}}
			if row.fallback {
				steps = append(steps, wireStep{"initialize", "2025-11-25", `{"jsonrpc":"2.0","id":2,"result":{"protocolVersion":"2025-06-18"}}`}, wireStep{"notifications/initialized", "", ""})
			}
			c := wire(t, row.declared, steps)
			a, err := c.open()
			if err != nil || (row.want == "protocol_fault" && !a.Faulted) || (row.want != "protocol_fault" && a.Kind != row.want) {
				t.Fatalf("%+v %v", a, err)
			}
			if row.fallback && c.revision != "2025-06-18" {
				t.Fatal(c.revision)
			}
		})
	}
}
func TestRPCError(t *testing.T) {
	c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", `{"jsonrpc":"2.0","id":1,"error":{"code":-32602,"message":"invalid arguments"}}`}})
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
	if err != nil || a.Kind != "rpc_error" || !strings.Contains(string(a.Message), "invalid arguments") {
		t.Fatalf("%+v %v", a, err)
	}
}
func TestMessageBoundary(t *testing.T) {
	for _, row := range []struct {
		name  string
		extra int
		class string
		cut   bool
	}{{"AtLimit", 0, "result", false}, {"OverLimit", 1, "", true}} {
		t.Run(row.name, func(t *testing.T) {
			prefix := `{"jsonrpc":"2.0","id":1,"result":{"content":"`
			suffix := `"}}`
			reply := prefix + strings.Repeat("x", 1048576-len(prefix)-len(suffix)+row.extra) + suffix
			c := wire(t, "2026-07-28", []wireStep{{"tools/call", "2026-07-28", reply}})
			a, err := c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
			if err != nil || a.Kind != row.class || a.Cut != row.cut || len(a.Message) != 1048576 {
				t.Fatalf("%s cut %v bytes %d err %v", a.Kind, a.Cut, len(a.Message), err)
			}
		})
	}
}
func TestCallTimeout(t *testing.T) {
	c := start(t, options(t, "known_good"))
	requireNames(t, c)
	// A past deadline, not a wall-clock assertion about a loaded runner.
	a, err := c.Call("get_item", json.RawMessage(`{"id":"a"}`), budget(unconfined.Budget{Duration: time.Nanosecond}, nil), nil)
	if err != nil || !a.Timeout || !a.Timing.OverBudget {
		t.Fatalf("%+v %v", a, err)
	}
	if a = call(t, c, "get_item", `{"id":"a"}`); !a.ServerEnded {
		t.Fatal(a.Kind)
	}
}

func TestInputReply(t *testing.T) {
	reqR, reqW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	outR, outW, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() {
		dec := json.NewDecoder(reqR)
		var req json.RawMessage
		if err := dec.Decode(&req); err != nil {
			done <- err
			return
		}
		if _, err := io.WriteString(outW, "{\"jsonrpc\":\"2.0\",\"id\":\"ask\",\"method\":\"elicitation/create\",\"params\":{}}\n"); err != nil {
			done <- err
			return
		}
		var reply struct {
			Version string `json:"jsonrpc"`
			ID      string `json:"id"`
			Error   struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if err := dec.Decode(&reply); err != nil {
			done <- err
			return
		}
		if reply.Version != "2.0" || reply.ID != "ask" || reply.Error.Code != -32601 {
			done <- fmt.Errorf("input reply %+v", reply)
			return
		}
		_, err := io.WriteString(outW, "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"content\":[]}}\n")
		done <- err
	}()
	c := &Client{input: reqW, output: outR, reader: bufio.NewReader(outR), revision: "2026-07-28"}
	a, err := c.exchange("tools/call", map[string]any{}, time.Now(), budget(unconfined.Budget{Duration: 30 * time.Second}, nil))
	if err != nil || !a.InputRequired {
		t.Errorf("%+v %v", a, err)
	}
	if err := reqW.Close(); err != nil {
		t.Error(err)
	}
	if err := outR.Close(); err != nil {
		t.Error(err)
	}
	if err := <-done; err != nil {
		t.Error(err)
	}
	if err := reqR.Close(); err != nil {
		t.Error(err)
	}
	if err := outW.Close(); err != nil {
		t.Error(err)
	}
}

// finishWirePeer publishes completion only after all peer-owned resources close.
func finishWirePeer(done chan<- error, peerErr error, output io.Closer) {
	done <- errors.Join(peerErr, closePipe(output))
}

type heldWireClose struct{ entered, release chan struct{} }

func (c heldWireClose) Close() error { close(c.entered); <-c.release; return nil }
func TestWireCompletionOrder(t *testing.T) {
	done := make(chan error, 1)
	returned := make(chan struct{})
	closer := heldWireClose{make(chan struct{}), make(chan struct{})}
	go func() { finishWirePeer(done, nil, closer); close(returned) }()
	<-closer.entered
	early := false
	select {
	case e := <-done:
		if e != nil {
			t.Error(e)
		}
		early = true
	default:
	}
	close(closer.release)
	if !early {
		if e := <-done; e != nil {
			t.Error(e)
		}
	}
	<-returned
	if early {
		t.Fatal("wire completion preceded stdout close")
	}
}
