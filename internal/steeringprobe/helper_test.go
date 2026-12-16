//go:build steering_probe && !scripted

package steeringprobe

import (
	"bufio"
	"debug/buildinfo"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/fakeapi"
	"github.com/vinnyp/press-quality-lab/internal/formtest"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func TestHelperGateway(t *testing.T) {
	helper := filepath.Join(t.TempDir(), "probe-helper")
	build := exec.Command("go", "build", "-tags=steering_probe", "-o", helper, "../../cmd/pql")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("build helper: %v %s", err, out)
	}
	info, err := buildinfo.ReadFile(helper)
	if err != nil {
		t.Fatal(err)
	}
	identity, err := gatewaywire.BuildIdentity(info)
	if err != nil {
		t.Fatal(err)
	}
	binary := formtest.BuildLiveFromManifest(t, "docs/specs/steering-collection-1.0/subjects/steer-forms.json", "steering")
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	}()
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	fixture, err := fakeapi.Load("../../testdata/fake-api/default.json")
	if err != nil {
		t.Fatal(err)
	}
	api := fakeapi.Start(t, fixture, false)
	env, err := unconfined.Environment(unconfined.Settings{Home: home, BaseName: "LIVE_SUBJECT_BASE_URL", BaseURL: api.URL + "/api", NeedsCredential: true, Credentials: map[string]string{"LIVE_SUBJECT_API_KEY": fixture.Credential.Key}, Declared: map[string]string{"LIVE_SUBJECT_STEERING": `{"tool_count":8,"page_size":3}`}})
	if err != nil {
		t.Fatal(err)
	}
	policy, err := ReadOnlyForwarded([]byte(`{"live":{"mcp":{"tools":[{"name":"echo_result","remote_effect":"none"},{"name":"write_item","remote_effect":"writes"}]}}}`), []string{"echo_result"})
	if err != nil {
		t.Fatal(err)
	}
	server, err := gateway.StartServer(mcp.Options{Workspace: w, Copy: copy, Args: []string{"mcp"}, Launcher: unconfined.Launcher{}, Environment: env, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}, gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1 << 20, MaxResultSizeChars: 4096, CallBound: 10 * time.Second, Forwarded: policy, RefusalText: "This tool is unavailable.", SubjectGoneText: "The subject has stopped.", SubjectFaultedText: "The subject returned a malformed answer.", PastBoundText: "The tool exceeded its time limit.", ResultTooLargeText: "The tool result exceeded its size limit.", MethodNotFoundText: "This method is unavailable.", InvalidRequestText: "The request is invalid.", ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	}()
	listener, err := gateway.Listen("", gateway.Config{Token: "synthetic-token", BuildID: identity, Version: 1, FrameBytes: 1 << 20, AcceptTimeout: 10 * time.Second, HelloTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
	}()
	served := make(chan error, 1)
	go func() {
		connection, err := listener.Accept()
		if err != nil {
			served <- err
			return
		}
		served <- errors.Join(server.Serve("connection_1", connection), connection.Close())
	}()
	dir := t.TempDir()
	configPath, names := filepath.Join(dir, "mcp.json"), filepath.Join(dir, "names.json")
	allowed, err := WriteMCPConfig(configPath, helper, listener.Path(), "synthetic-token", "synthetic-build", names, 1, 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	if allowed != "mcp__service__*" {
		t.Fatalf("allowed prefix %q", allowed)
	}
	raw, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	var config struct {
		Servers map[string]struct {
			Command string
			Args    []string
		} `json:"mcpServers"`
	}
	if err := json.Unmarshal(raw, &config); err != nil {
		t.Fatal(err)
	}
	if len(config.Servers) != 1 {
		t.Fatalf("servers %s", raw)
	}
	entry := config.Servers["service"]
	child := exec.Command(entry.Command, entry.Args...)
	child.Env = []string{"HOME=" + dir, "PATH=/usr/bin:/bin"}
	stdin, err := child.StdinPipe()
	if err != nil {
		t.Fatal(err)
	}
	stdout, err := child.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	child.Stderr = os.Stderr
	if err := child.Start(); err != nil {
		t.Fatal(err)
	}
	// All requests are emitted before reading results, like a pipelined MCP client.
	requests := []string{`{"jsonrpc":"2.0","id":1,"method":"initialize"}`, `{"jsonrpc":"2.0","method":"notifications/initialized"}`, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`, `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"echo_result"}}`, `{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"write_item"}}`}
	for _, request := range requests {
		if _, err := io.WriteString(stdin, request+"\n"); err != nil {
			t.Fatal(err)
		}
	}
	scanner := bufio.NewScanner(stdout)
	responses := []string{}
	for len(responses) < 4 && scanner.Scan() {
		responses = append(responses, scanner.Text())
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if err := stdin.Close(); err != nil {
		t.Fatal(err)
	}
	if err := child.Wait(); err != nil {
		t.Fatal(err)
	}
	if err := <-served; err != nil {
		t.Fatal(err)
	}
	if len(responses) != 4 || !strings.Contains(responses[1], "synthetic_000007") || !strings.Contains(responses[2], fixture.Credential.Key) || !strings.Contains(responses[3], `"isError":true`) || !strings.Contains(responses[3], "This tool is unavailable.") {
		t.Fatalf("responses %q", responses)
	}
	calls, err := os.ReadFile(filepath.Join(home, "steering-calls.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if strings.Count(string(calls), "\n") != 1 || !strings.Contains(string(calls), "echo_result") || strings.Contains(string(calls), "write_item") {
		t.Fatalf("subject log %s", calls)
	}
	journal := server.CallJournal()
	if len(journal) != 2 || journal[0].Outcome != "forwarded" || journal[1].Outcome != "refused_outside_forwarded_set" {
		t.Fatalf("journal %+v", journal)
	}
	data, err := os.ReadFile(names)
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != `["HOME","PATH"]` {
		t.Fatalf("environment names %s", data)
	}
}
