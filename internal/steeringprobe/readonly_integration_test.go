//go:build steering_probe && !scripted

package steeringprobe

import (
	"encoding/json"
	"errors"
	"net"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestReadOnlyRelaySubject(t *testing.T) {
	fixture, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, fixture, false)
	t.Setenv("LIVE_SUBJECT_API_KEY", fixture.Credential.Key)
	root := t.TempDir()
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	bytes, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "subject"), bytes, 0700); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(kitpath.Resolve(".", kitpath.Active) + "/cases/case-419/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	var file map[string]any
	if err := json.Unmarshal(raw, &file); err != nil {
		t.Fatal(err)
	}
	file["binary"], file["seed"] = "subject", nil
	live, ok := file["live"].(map[string]any)
	if !ok {
		t.Fatal("live fixture missing")
	}
	live["origin"] = api.URL
	live["store_env"] = "SYNTHETIC_STORE"
	live["env"] = map[string]any{"LIVE_SUBJECT_STEERING": `{"tool_count":8,"page_size":3,"listing_request":true}`}
	live["runbooks"], live["modes"] = []any{}, []any{}
	mcpConfig, ok := live["mcp"].(map[string]any)
	if !ok {
		t.Fatal("MCP fixture missing")
	}
	tools, ok := mcpConfig["tools"].([]any)
	if !ok {
		t.Fatal("tool fixture missing")
	}
	reader, ok := tools[0].(map[string]any)
	if !ok {
		t.Fatal("reader fixture missing")
	}
	writer, ok := tools[3].(map[string]any)
	if !ok {
		t.Fatal("writer fixture missing")
	}
	reader["name"], writer["name"] = "echo_result", "write_item"
	mcpConfig["tools"], mcpConfig["output_budget"], mcpConfig["revision"] = []any{reader, writer}, "none", "2025-11-25"
	raw, err = json.Marshal(file)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := subject.Parse(raw); err != nil {
		t.Fatalf("synthetic subject: %v", err)
	}
	path := filepath.Join(root, "subject.json")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	// Invalid configured sets fail before a relay binary or a subject process exists.
	for _, name := range []string{"write_item", "undeclared"} {
		scratch := t.TempDir()
		w, err := throwaway.BeginAt(filepath.Join(scratch, "work"))
		if err != nil {
			t.Fatal(err)
		}
		_, _, _, _, got := readOnlyOptions(t, w, scratch, path, []string{name})
		if got == nil || got.Error() != "configured tool is not declared read-only: "+name {
			t.Fatalf("preflight %s: %v", name, got)
		}
		if _, err := os.Lstat(filepath.Join(scratch, "pql-relay")); !os.IsNotExist(err) {
			t.Fatalf("relay built before refusal: %v", err)
		}
		if err := w.Remove(); err != nil {
			t.Fatal(err)
		}
	}
	w, err := throwaway.BeginAt(filepath.Join(root, "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	options, forwarded, masker, closeRelay, err := readOnlyOptions(t, w, root, path, []string{"echo_result"})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := closeRelay(); err != nil {
			t.Error(err)
		}
	}()
	server, err := gateway.StartServer(options, probeServerConfig(masker, forwarded))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	}()
	client, peer := net.Pipe()
	done := make(chan error, 1)
	go func() { done <- errors.Join(server.Serve("synthetic", peer), peer.Close()) }()
	for i, name := range []string{"echo_result", "write_item"} {
		request, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": i, "method": "tools/call", "params": map[string]any{"name": name}})
		if err != nil {
			t.Fatal(err)
		}
		if err := gatewaywire.WriteFrame(client, request, 1<<20); err != nil {
			t.Fatal(err)
		}
		response, err := gatewaywire.ReadFrame(client, 1<<20)
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			var answer struct {
				Error  json.RawMessage `json:"error"`
				Result *struct {
					IsError bool `json:"isError"`
					Content []struct {
						Type string `json:"type"`
						Text string `json:"text"`
					} `json:"content"`
				} `json:"result"`
			}
			if err := json.Unmarshal(response, &answer); err != nil {
				t.Fatal(err)
			}
			if len(answer.Error) != 0 || answer.Result == nil || answer.Result.IsError || len(answer.Result.Content) != 1 || answer.Result.Content[0].Type != "text" || answer.Result.Content[0].Text != strings.Repeat("*", len(fixture.Credential.Key)) {
				t.Fatalf("reader response is not a masked successful tool result: %s", response)
			}
			for _, form := range livemask.EncodeForms(fixture.Credential.Key) {
				if strings.Contains(string(response), form.Text) {
					t.Fatalf("reader response contains credential form: %s", response)
				}
			}
		}
		if i == 1 && (!strings.Contains(string(response), `"isError":true`) || !strings.Contains(string(response), "This tool is unavailable in this session.")) {
			t.Fatalf("writer response %s", response)
		}
	}
	if err := client.Close(); err != nil {
		t.Fatal(err)
	}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	journal := server.CallJournal()
	if len(journal) != 2 || journal[0].Outcome != "forwarded" || journal[1].Outcome != "refused_outside_forwarded_set" {
		t.Fatalf("journal %+v", journal)
	}
	home := ""
	for _, pair := range options.Environment {
		if strings.HasPrefix(pair, "HOME=") {
			home = strings.TrimPrefix(pair, "HOME=")
		}
	}
	storeSeen := false
	for _, pair := range options.Environment {
		if pair == "SYNTHETIC_STORE="+filepath.Join(home, ".local/share/live-subject/store.json") {
			storeSeen = true
		}
	}
	if !storeSeen {
		t.Fatal("declared store environment was not supplied")
	}
	calls, err := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(calls), "echo_result") || strings.Contains(string(calls), "write_item") || strings.Count(string(calls), "\n") != 1 {
		t.Fatalf("call log %s", calls)
	}
	deadline := time.Now().Add(10 * time.Second)
	for len(api.API.Requests()) < 2 && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	requests := api.API.Requests()
	if len(requests) != 2 || requests[0].EscapedPath != "/.well-known/pql-fake-api-identity" || requests[1].Method != "GET" || requests[1].EscapedPath != "/api/widgets" {
		t.Fatalf("loopback upstream %+v", requests)
	}
}
