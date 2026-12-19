package gateway

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

type processLauncher struct{}

func (processLauncher) StartInDirectory(path, directory string, args, environment []string, files []*os.File) (*os.Process, error) {
	return os.StartProcess(path, args, &os.ProcAttr{Dir: directory, Env: environment, Files: files, Sys: &syscall.SysProcAttr{Setpgid: true}})
}

// The parent owns every temporary directory. The helper only speaks JSON-RPC.
func TestGatewaySubjectHelper(t *testing.T) {
	if os.Getenv("GATEWAY_SUBJECT_HELPER") != "1" {
		return
	}
	err := runSubject(os.Stdin, os.Stdout)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
func runSubject(input io.Reader, output io.Writer) error {
	decoder := json.NewDecoder(bufio.NewReader(input))
	encoder := json.NewEncoder(output)
	for {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Cursor    string `json:"cursor"`
				Name      string `json:"name"`
				Arguments struct {
					RPCError bool            `json:"rpc_error"`
					Oversize bool            `json:"oversize"`
					Message  json.RawMessage `json:"message"`
				} `json:"arguments"`
			} `json:"params"`
			Error struct {
				Code int `json:"code"`
			} `json:"error"`
		}
		if err := decoder.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if req.ID == nil {
			continue
		}
		response := map[string]any{"jsonrpc": "2.0", "id": req.ID}
		switch req.Method {
		case "initialize":
			response["result"] = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "synthetic", "version": "1"}, "instructions": "synthetic_key_12345678"}
		case "tools/list":
			if req.Params.Cursor == "" {
				response["result"] = map[string]any{"tools": []any{map[string]any{"name": "zebra", "inputSchema": map[string]string{"type": "object"}}, map[string]any{"name": "hang"}}, "nextCursor": "second"}
			} else {
				response["result"] = map[string]any{"tools": []any{map[string]any{"name": "echo", "description": "original", "inputSchema": map[string]string{"type": "object"}, "_meta": map[string]string{"drop": "yes"}}}}
			}
		case "tools/call":
			if req.Params.Arguments.RPCError {
				rpc := map[string]any{"code": -32000, "data": map[string]any{"ignored": true}}
				if req.Params.Arguments.Message != nil {
					rpc["message"] = req.Params.Arguments.Message
				}
				if req.Params.Arguments.Oversize {
					// One byte past QL48's message bound once enveloped.
					rpc["message"] = strings.Repeat("m", 1<<20)
				}
				response["error"] = rpc
				break
			}
			if req.Params.Name == "hang" {
				time.Sleep(time.Minute)
			}
			if req.Params.Name == "zebra" {
				return nil
			}
			if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/tools/list_changed"}); err != nil {
				return err
			}
			if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": "sampling_request", "method": "sampling/createMessage", "params": map[string]any{}}); err != nil {
				return err
			}
			var refusal struct {
				ID    string `json:"id"`
				Error struct {
					Code int `json:"code"`
				} `json:"error"`
			}
			if err := decoder.Decode(&refusal); err != nil {
				return err
			}
			if refusal.ID != "sampling_request" || refusal.Error.Code != -32601 {
				return fmt.Errorf("sampling was not refused: %+v", refusal)
			}
			response["result"] = map[string]any{"content": []any{map[string]string{"type": "text", "text": "sampling refused"}}}
		default:
			return fmt.Errorf("unexpected method %s", req.Method)
		}
		if err := encoder.Encode(response); err != nil {
			return err
		}
	}
}
func startProcessServer(t *testing.T) *Server {
	t.Helper()
	executable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	workspace, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := workspace.Remove(); err != nil {
			t.Error(err)
		}
	})
	copy, err := workspace.StageLive(executable, true, filepath.Dir(executable))
	if err != nil {
		t.Fatal(err)
	}
	home, err := workspace.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	options := mcp.Options{Workspace: workspace, Copy: copy, Args: []string{"-test.run=^TestGatewaySubjectHelper$"}, Launcher: processLauncher{}, Environment: []string{"HOME=" + home, "GATEWAY_SUBJECT_HELPER=1"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}
	config := fixture(t, &fakeSubject{}, "").config
	config.CallBound = 10 * time.Second
	config.Forwarded["zebra"] = 1
	config.Forwarded["hang"] = 1
	s, err := StartServer(options, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := s.Close(); err != nil {
			t.Error(err)
		}
	})
	return s
}
func TestServerSubjectProtocol(t *testing.T) {
	s := startProcessServer(t)
	before := request(t, s, "1", "tools/list", `{}`)
	if string(s.CanonicalTools()) != `[{"_meta":{"anthropic/maxResultSizeChars":765},"description":"original","inputSchema":{"type":"object"},"name":"echo"},{"_meta":{"anthropic/maxResultSizeChars":765},"name":"hang"},{"_meta":{"anthropic/maxResultSizeChars":765},"inputSchema":{"type":"object"},"name":"zebra"}]` {
		t.Fatalf("canonical tools = %s", s.CanonicalTools())
	}
	out := request(t, s, "2", "tools/call", `{"name":"echo"}`)
	if string(out["result"]) != `{"content":[{"text":"sampling refused","type":"text"}]}` {
		t.Fatalf("call = %s", out["result"])
	}
	after := request(t, s, "3", "tools/list", `{}`)
	if string(before["result"]) != string(after["result"]) {
		t.Fatalf("list changed: %s -> %s", before["result"], after["result"])
	}
	out = request(t, s, "4", "tools/call", `{"name":"zebra"}`)
	if string(out["result"]) != `{"content":[{"text":"gone","type":"text"}],"isError":true}` {
		t.Fatalf("exit result = %s", out["result"])
	}
	records := s.CallJournal()
	if len(records) != 2 || records[1].Outcome != "subject_gone" || !records[1].SubjectExited {
		t.Fatalf("exit journal = %+v", records)
	}
}

func TestServerSubjectTimeoutThenGone(t *testing.T) {
	s := startProcessServer(t)
	// The hang has its own short bound; ordinary calls retain the load-tolerant bound.
	s.config.CallBound = 50 * time.Millisecond
	out := request(t, s, "1", "tools/call", `{"name":"hang"}`)
	if string(out["result"]) != `{"content":[{"text":"late","type":"text"}],"isError":true}` {
		t.Fatalf("hang result = %s", out["result"])
	}
	s.config.CallBound = 10 * time.Second
	out = request(t, s, "2", "tools/call", `{"name":"echo"}`)
	if string(out["result"]) != `{"content":[{"text":"gone","type":"text"}],"isError":true}` {
		t.Fatalf("later result = %s", out["result"])
	}
	records := s.CallJournal()
	if len(records) != 2 || records[0].Outcome != "past_bound" || !records[0].SubjectExited || records[1].Outcome != "subject_gone" || records[1].SubjectExited {
		t.Fatalf("journal = %+v", records)
	}
}

func TestServerSubjectRPCErrorMessages(t *testing.T) {
	for _, row := range []struct{ name, arguments, text string }{
		{"String", `{"rpc_error":true,"message":"ordinary"}`, "ordinary"},
		{"Number", `{"rpc_error":true,"message":42}`, "faulted"},
		{"Null", `{"rpc_error":true,"message":null}`, "faulted"},
		{"Missing", `{"rpc_error":true}`, "faulted"},
	} {
		t.Run(row.name, func(t *testing.T) {
			s := startProcessServer(t)
			out := request(t, s, "1", "tools/call", `{"name":"echo","arguments":`+row.arguments+`}`)
			want := `{"content":[{"text":"` + row.text + `","type":"text"}],"isError":true}`
			if string(out["result"]) != want || out["error"] != nil {
				t.Fatalf("response = %s error = %s want %s", out["result"], out["error"], want)
			}
			journal := s.CallJournal()
			if len(journal) != 1 || journal[0].Outcome != "forwarded" || len(journal[0].RPCError) == 0 {
				t.Fatalf("error response must remain forwarded with RPC error evidence: %+v", journal)
			}
		})
	}
}
