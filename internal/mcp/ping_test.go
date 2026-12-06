package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"os"
	"testing"
	"time"
)

func TestPeerRequests(t *testing.T) {
	for _, phase := range []string{"Start", "Listing", "Call"} {
		for _, method := range []string{"ping", "elicitation"} {
			t.Run(phase+"_"+method, func(t *testing.T) {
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
					peerMethod := method
					if method == "elicitation" {
						peerMethod = "elicitation/create"
					}
					if _, err := fmt.Fprintf(outW, "{\"jsonrpc\":\"2.0\",\"id\":\"ask\",\"method\":%q,\"params\":{}}\n", peerMethod); err != nil {
						done <- err
						return
					}
					var reply struct {
						Version string         `json:"jsonrpc"`
						ID      string         `json:"id"`
						Result  map[string]any `json:"result"`
						Error   struct {
							Code int `json:"code"`
						} `json:"error"`
					}
					if err := dec.Decode(&reply); err != nil {
						done <- err
						return
					}
					var replyErr error
					if reply.Version != "2.0" || reply.ID != "ask" || method == "ping" && (reply.Result == nil || len(reply.Result) != 0 || reply.Error.Code != 0) || method != "ping" && (reply.Error.Code != -32601 || reply.Result != nil) {
						replyErr = fmt.Errorf("peer reply %+v", reply)
					}
					_, err := io.WriteString(outW, "{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"2026-07-28\",\"tools\":[],\"content\":[]}}\n")
					if err != nil {
						done <- err
						return
					}
					done <- replyErr
				}()
				c := &Client{startClock: time.Now(), options: Options{Revision: "2026-07-28", Budget: budget(unconfined.Budget{Duration: 30 * time.Second}, nil)}, input: reqW, output: outR, reader: bufio.NewReader(outR), revision: "2026-07-28"}
				var a Answer
				switch phase {
				case "Start":
					a, err = c.open()
				case "Listing":
					_, a, err = c.List()
				case "Call":
					a, err = c.exchange("tools/call", map[string]any{}, time.Now(), c.options.Budget)
				}
				if err != nil || a.Kind != "result" || a.InputRequired != (method != "ping") {
					t.Errorf("%+v %v", a, err)
				}
				for _, file := range []*os.File{reqW, outR} {
					if err := file.Close(); err != nil {
						t.Error(err)
					}
				}
				if err := <-done; err != nil {
					t.Error(err)
				}
				for _, file := range []*os.File{reqR, outW} {
					if err := file.Close(); err != nil {
						t.Error(err)
					}
				}
			})
		}
	}
}
