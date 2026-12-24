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
	rejectDiscover   bool
	listPages        int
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
	case "server/discover":
		result["protocolVersion"] = "2026-07-28"
	case "initialize":
		result["protocolVersion"] = s.revision
	case "tools/list":
		result["tools"] = []any{}
		s.listPages++
		if s.listPages == 1 {
			result["nextCursor"] = "second_page"
		}
	case "tools/call":
		result["content"] = []any{}
	default:
		return 0, fmt.Errorf("unexpected method %v", request["method"])
	}
	response := map[string]any{"jsonrpc": "2.0", "id": request["id"], "result": result}
	if s.requirePublished && request["method"] != "initialize" {
		meta, metaOK := params["_meta"].(map[string]any)
		_, capsOK := meta["io.modelcontextprotocol/clientCapabilities"].(map[string]any)
		if !metaOK || meta["io.modelcontextprotocol/protocolVersion"] != "2026-07-28" || !capsOK {
			delete(response, "result")
			response["error"] = map[string]any{"code": -32602, "message": "published request metadata required"}
		}
	}
	if s.rejectDiscover && request["method"] == "server/discover" {
		delete(response, "result")
		response["error"] = map[string]any{"code": -32601, "message": "method not found"}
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
	serverRevision := revision
	if serverRevision == "" {
		serverRevision = "2025-11-25"
	}
	server := &metaServer{output: writer, revision: serverRevision, requirePublished: requirePublished}
	// No process is started: exercise the production opening and request encoder
	// through real JSON bytes and the same pipe reader as a launched client.
	c := &Client{options: Options{Revision: revision, Budget: func(time.Duration) (Timing, error) { return Timing{}, nil }}, input: server, output: reader, reader: bufio.NewReader(reader)}
	return c, server
}

func expectedRequestMeta() map[string]any {
	// The published names come from MCP revision 2026-07-28's RequestMetaObject:
	// https://github.com/modelcontextprotocol/modelcontextprotocol/blob/main/schema/2026-07-28/schema.ts
	// protocolVersion and clientCapabilities are required; clientInfo is optional,
	// an Implementation with name and version.
	return map[string]any{
		"io.modelcontextprotocol/protocolVersion":    "2026-07-28",
		"io.modelcontextprotocol/clientCapabilities": map[string]any{},
		"io.modelcontextprotocol/clientInfo":         map[string]any{"name": "pql", "version": "1"},
		"protocolVersion":                            "2026-07-28",
		"capabilities":                               map[string]any{},
	}
}

// QL48: stateless requests and discovery carry the required metadata before any fallback.
func TestStatelessRequestMeta(t *testing.T) {
	for _, row := range []struct {
		name, revision string
		published      bool
	}{
		{name: "Undeclared"},
		{name: "Declared", revision: "2026-07-28"},
		{name: "PublishedOnly", published: true},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, server := metaClient(t, row.revision, row.published)
			if a, err := c.open(); err != nil || a.Kind != "result" || a.Faulted || c.Revision() != "2026-07-28" {
				t.Fatalf("opening revision %q: %+v %v", c.Revision(), a, err)
			}
			exerciseMetaTools(t, c)
			methods := []string{"server/discover", "tools/list", "tools/list", "tools/call"}
			assertMetaMethods(t, server, methods)
			for i, request := range server.requests {
				params, ok := request["params"].(map[string]any)
				if !ok {
					t.Fatal("params missing")
				}
				if !reflect.DeepEqual(params["_meta"], expectedRequestMeta()) {
					t.Errorf("%s request %d _meta = %#v, want %#v", methods[i], i, params["_meta"], expectedRequestMeta())
				}
				cursor, present := params["cursor"]
				if present != (i == 2) || (present && cursor != "second_page") {
					t.Errorf("%s request %d cursor = %v, present %v", methods[i], i, cursor, present)
				}
			}
		})
	}
}

func exerciseMetaTools(t *testing.T, c *Client) {
	t.Helper()
	if _, a, err := c.List(); err != nil || a.Kind != "result" {
		t.Fatalf("listing: %+v %v", a, err)
	}
	if a, err := c.Call("test", json.RawMessage(`{}`), c.options.Budget, nil); err != nil || a.Kind != "result" {
		t.Fatalf("call: %+v %v", a, err)
	}
}

func assertMetaMethods(t *testing.T, server *metaServer, methods []string) {
	t.Helper()
	if len(server.requests) != len(methods) {
		t.Fatalf("requests: %v, want methods %v", server.requests, methods)
	}
	for i, request := range server.requests {
		if request["method"] != methods[i] {
			t.Fatalf("request %d method: %v, want %s", i, request["method"], methods[i])
		}
	}
}

// QL48: stateless requests and discovery carry the required metadata before any fallback.
func TestLegacyMetaDiscoveryFallback(t *testing.T) {
	c, server := metaClient(t, "", false)
	server.rejectDiscover = true
	if a, err := c.open(); err != nil || a.Kind != "result" || a.Faulted || c.Revision() != "2025-11-25" {
		t.Fatalf("fallback revision %q: %+v %v", c.Revision(), a, err)
	}
	exerciseMetaTools(t, c)
	assertMetaMethods(t, server, []string{"server/discover", "initialize", "notifications/initialized", "tools/list", "tools/list", "tools/call"})
	for i, request := range server.requests {
		params, ok := request["params"].(map[string]any)
		if i == 2 {
			// The initialized notification may omit params entirely.
			if _, present := request["params"]; present && !ok {
				t.Fatal("notification params is not an object")
			}
		} else if !ok {
			t.Fatal("params missing")
		}
		if i == 0 {
			if !reflect.DeepEqual(params["_meta"], expectedRequestMeta()) {
				t.Errorf("discover _meta = %#v, want %#v", params["_meta"], expectedRequestMeta())
			}
		} else if meta, present := params["_meta"]; present {
			t.Errorf("legacy %s has _meta: %v", request["method"], meta)
		}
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
			methods := []string{"initialize", "notifications/initialized", "tools/list", "tools/list", "tools/call"}
			if len(server.requests) != len(methods) {
				t.Fatalf("requests: %v", server.requests)
			}
			for i, request := range server.requests {
				if request["method"] != methods[i] {
					t.Fatalf("method: %v", request["method"])
				}
				if i == 1 {
					if params, ok := request["params"].(map[string]any); ok {
						if meta, present := params["_meta"]; present {
							t.Fatalf("legacy notification has _meta: %v", meta)
						}
					}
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
