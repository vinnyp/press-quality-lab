package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func replayMaskedStartScenario(t *testing.T, p grade.Planned, w *throwaway.Workspace, checked *unconfined.CheckedRelay, home string) {
	t.Helper()
	start := plan.ServerStartKey(nil, "mcp", 1)
	call := plan.ToolCallKey(start, "get_item", plan.Object{}, 1)
	digest, err := jcs.Digest(start)
	if err != nil {
		t.Fatal(err)
	}
	rows := []strictjson.Object{}
	for _, status := range []string{"503", "200"} {
		class := "answered"
		if status == "503" {
			class = "remote-failed"
		}
		rows = append(rows, strictjson.Object{"key": start, "request": strictjson.Object{"method": "GET", "target": "widgets", "body": nil}, "credentials": strictjson.Array{}, "response": strictjson.Object{"status": strictjson.Number(status), "headers": strictjson.Array{strictjson.Array{"Content-Type", "application/json"}}, "body": `{"n":pqlmasked000000af}`}, "class": class, "closed": "completed"})
	}
	// No credential is needed by this synthetic server, and no live API is used.
	live := liveObject(p.Subject["live"])
	live["credentials"] = strictjson.Array{}
	for _, tool := range liveArray(liveObject(live["mcp"])["tools"]) {
		liveObject(tool)["needs_credential"] = false
	}
	set := &recording.ReplaySet{Facts: strictjson.Object{"recording_version": "1", "synthetic": strictjson.Object{"loopback_identity": true, "synthetic_credentials": true}}, Exchanges: map[string][]strictjson.Object{digest: rows}}
	source, finish, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := finish(); err != nil {
			t.Error(err)
		}
	})
	own, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	spec := observe.Spec{HomePath: home, BudgetSeconds: 30, Preimage: plan.Object{"family": "mcp", "probe": "call"}}
	check := plan.Check{Keys: []plan.Object{call}}
	first := `{"key":{"family":"mcp","kind":"server_start","occurrence":1,"runbook":null},"method":"GET","ordinal":1,"position":1}`
	want := `{"key":{"family":"mcp","kind":"server_start","occurrence":1,"runbook":null},"method":"GET","ordinal":2,"position":1}`
	for _, key := range []plan.Object{call, plan.ToolCallKey(start, "get_item", plan.Object{}, 2), start} {
		if _, err := source.Invoke(observe.Key(key), spec, observe.LiveInput{}); err != nil {
			t.Fatalf("invoke %s: %v", strictjson.Write(key), err)
		}
		for _, guard := range []bool{true, false} {
			deps := decide.ReplayDependencies(check, plan.Plan{}, own.replayServedResponses(), guard)
			if len(deps) != 2 || deps[0].Name != first || deps[1].Name != want || !deps[0].Broken || !deps[0].Masked || !deps[1].Broken || !deps[1].Masked {
				t.Fatalf("guard=%v dependencies=%+v", guard, deps)
			}
		}
	}
}

func TestReplayMaskStartServer(t *testing.T) {
	base := os.Getenv("LIVE_SUBJECT_BASE_URL")
	if base == "" {
		t.Skip("subprocess fixture")
	}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var request struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &request); err != nil {
			t.Fatal(err)
		}
		var result any
		switch request.Method {
		case "server/discover":
			for range 2 {
				target, err := url.Parse(base + "/widgets")
				if err != nil {
					t.Fatal(err)
				}
				conn, err := net.Dial("tcp", target.Host)
				if err != nil {
					t.Fatal(err)
				}
				if _, err := fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host); err != nil {
					t.Fatal(err)
				}
				_, readErr := io.Copy(io.Discard, conn)
				closeErr := conn.Close()
				if readErr != nil || closeErr != nil {
					t.Fatalf("response: %v %v", readErr, closeErr)
				}
			}
			result = map[string]any{"supportedVersions": []string{"2026-07-28"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "get_item"}}}
		case "tools/call":
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "called"}}}
		default:
			continue
		}
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": request.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}
