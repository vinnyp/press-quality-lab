package mcp

import (
	"bufio"
	"encoding/json"
	"fmt"
	"os"
	"reflect"
	"testing"
	"time"
)

// metaServer responds at the client's serialized write boundary. Its optional
// guard reads only published names, independently of the sealed live subject.
type metaServer struct {
	output           *os.File
	revision         string
	requirePublished bool
	requests         []map[string]any
}

func (s *metaServer) SetWriteDeadline(time.Time) error { return nil }
func (s *metaServer) Close() error                     { return nil }
func (s *metaServer) Write(b []byte) (int, error) {
	var request map[string]any
	if err := json.Unmarshal(b, &request); err != nil {
		return 0, err
	}
	s.requests = append(s.requests, request)
	if _, ok := request["id"]; !ok {
		return len(b), nil
	}
	params, ok := request["params"].(map[string]any)
	if !ok {
		return 0, fmt.Errorf("request lacks params")
	}
	result := map[string]any{}
	switch request["method"] {
	case "server/discover", "initialize":
		result["protocolVersion"] = s.revision
	case "tools/list":
		result["tools"] = []any{}
	case "tools/call":
		result["content"] = []any{}
	default:
		return 0, fmt.Errorf("unexpected method %v", request["method"])
	}
	response := map[string]any{"jsonrpc": "2.0", "id": request["id"], "result": result}
	if s.requirePublished {
		meta, metaOK := params["_meta"].(map[string]any)
		capabilities, capsOK := meta["io.modelcontextprotocol/clientCapabilities"].(map[string]any)
		if !metaOK || meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" || !capsOK || len(capabilities) != 0 {
			delete(response, "result")
			response["error"] = map[string]any{"code": -32602, "message": "published request metadata required"}
		}
	}
	data, err := json.Marshal(response)
	if err != nil {
		return 0, err
	}
	if _, err := s.output.Write(append(data, '\n')); err != nil {
		return 0, err
	}
	return len(b), nil
}

func metaClient(t *testing.T, revision string, requirePublished bool) (*Client, *metaServer) {
	t.Helper()
	reader, writer, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := reader.Close(); err != nil {
			t.Error(err)
		}
		if err := writer.Close(); err != nil {
			t.Error(err)
		}
	})
	server := &metaServer{output: writer, revision: revision, requirePublished: requirePublished}
	// No process is started: exercise the production opening and request encoder
	// through real JSON bytes and the same pipe reader as a launched client.
	c := &Client{options: Options{Revision: revision, Budget: func(time.Duration) (Timing, error) { return Timing{}, nil }}, input: server, output: reader, reader: bufio.NewReader(reader)}
	return c, server
}

func TestStatelessRequestMeta(t *testing.T) {
	c, server := metaClient(t, "2026-07-28", false)
	a, err := c.open()
	if err != nil || a.Kind != "result" {
		t.Fatalf("opening: %+v %v", a, err)
	}
	if _, a, err := c.List(); err != nil || a.Kind != "result" {
		t.Fatalf("listing: %+v %v", a, err)
	}
	if a, err := c.Call("test", json.RawMessage(`{}`), c.options.Budget, nil); err != nil || a.Kind != "result" {
		t.Fatalf("call: %+v %v", a, err)
	}
	want := map[string]any{
		"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "pql", "version": "1"},
		"protocolVersion":                            "2026-07-28",
		"capabilities":                               map[string]any{},
	}
	methods := []string{"server/discover", "tools/list", "tools/call"}
	if len(server.requests) != len(methods) {
		t.Fatalf("requests: %v", server.requests)
	}
	for i, method := range methods {
		t.Run([]string{"Discover", "List", "Call"}[i], func(t *testing.T) {
			request := server.requests[i]
			if request["method"] != method {
				t.Fatalf("method: %v", request["method"])
			}
			params, ok := request["params"].(map[string]any)
			if !ok {
				t.Fatal("params missing")
			}
			if !reflect.DeepEqual(params["_meta"], want) {
				t.Fatalf("_meta = %#v, want %#v", params["_meta"], want)
			}
		})
	}
}

func TestPublishedMetaOpening(t *testing.T) {
	c, server := metaClient(t, "2026-07-28", true)
	a, err := c.open()
	if err != nil || a.Kind != "result" || a.Faulted || c.Revision() != "2026-07-28" {
		t.Fatalf("opening: %+v %v", a, err)
	}
	if len(server.requests) != 1 || server.requests[0]["method"] != "server/discover" {
		t.Fatalf("requests: %v", server.requests)
	}
}

func TestLegacyRequestsWithoutMeta(t *testing.T) {
	for _, revision := range []string{"2025-11-25", "2025-06-18"} {
		t.Run(map[string]string{"2025-11-25": "November", "2025-06-18": "June"}[revision], func(t *testing.T) {
			c, server := metaClient(t, revision, false)
			if a, err := c.open(); err != nil || a.Kind != "result" {
				t.Fatalf("opening: %+v %v", a, err)
			}
			if _, a, err := c.List(); err != nil || a.Kind != "result" {
				t.Fatalf("listing: %+v %v", a, err)
			}
			if a, err := c.Call("test", json.RawMessage(`{}`), c.options.Budget, nil); err != nil || a.Kind != "result" {
				t.Fatalf("call: %+v %v", a, err)
			}
			methods := []string{"initialize", "notifications/initialized", "tools/list", "tools/call"}
			if len(server.requests) != len(methods) {
				t.Fatalf("requests: %v", server.requests)
			}
			for i, request := range server.requests {
				if request["method"] != methods[i] {
					t.Fatalf("method: %v", request["method"])
				}
				if i == 1 {
					continue
				}
				params, ok := request["params"].(map[string]any)
				if !ok {
					t.Fatal("params missing")
				}
				if meta, present := params["_meta"]; present {
					t.Fatalf("legacy %s has _meta: %v", methods[i], meta)
				}
				if i == 0 && !reflect.DeepEqual(params["clientInfo"], map[string]any{"name": "pql", "version": "1"}) {
					t.Fatalf("legacy clientInfo: %v", params["clientInfo"])
				}
			}
		})
	}
}
