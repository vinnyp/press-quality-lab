package main

import (
	"bufio"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

// The parent owns the home; the helper exits on the engine's group teardown.
func TestU15LeakServer(t *testing.T) {
	surface := os.Getenv("SYNTH_LEAK_SURFACE")
	if surface == "" {
		t.Skip("subprocess fixture")
	}
	supplied := os.Getenv("LIVE_SUBJECT_API_KEY")
	if surface == "LeakHome" {
		if err := os.WriteFile("transient", []byte(supplied), 0600); err != nil {
			t.Fatal(err)
		}
	}
	if surface == "LeakShutdown" || surface == "LeakHome" {
		signals := make(chan os.Signal, 1)
		signal.Notify(signals, syscall.SIGTERM)
		go func() {
			<-signals
			if surface == "LeakHome" {
				if os.Remove("transient") != nil || os.WriteFile("shutdown", []byte(supplied), 0600) != nil {
					os.Exit(1)
				}
				os.Exit(0)
			}
			// A shutdown tail appears only after the still-running relay answers.
			target, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/shutdown")
			if err != nil {
				os.Exit(1)
			}
			connection, err := net.DialTimeout("tcp", target.Host, 30*time.Second)
			if err != nil {
				os.Exit(1)
			}
			if err = connection.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
				os.Exit(1)
			}
			if _, err = fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host); err != nil {
				os.Exit(1)
			}
			if _, err = bufio.NewReader(connection).ReadString('\n'); err != nil {
				os.Exit(1)
			}
			if err = connection.Close(); err != nil {
				os.Exit(1)
			}
			if _, err := fmt.Fprintln(os.Stdout, supplied); err != nil {
				os.Exit(1)
			}
			os.Exit(0)
		}()
	}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			t.Fatal(err)
		}
		var result any
		switch req.Method {
		case "server/discover":
			if surface == "LeakRelaunch" {
				u15LeakStartRequest(t)
				os.Exit(0)
			}
			result = map[string]any{"protocolVersion": "2026-07-28"}
		case "initialize":
			if surface == "LeakRelaunch" {
				u15LeakStartRequest(t)
			}
			result = map[string]any{"protocolVersion": "2026-07-28", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]any{"name": "synthetic", "version": "1"}}
			if surface == "LeakRelaunch" {
				result = map[string]any{"protocolVersion": "2025-11-25"}
			}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "list_items"}}}
		case "tools/call":
			target, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/widgets")
			if err != nil {
				t.Fatal(err)
			}
			connection, err := net.Dial("tcp", target.Host)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: %s\r\nX-API-Key: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host, supplied); err != nil {
				t.Fatal(err)
			}
			reader := bufio.NewReader(connection)
			status, err := reader.ReadString('\n')
			if err != nil {
				t.Fatal(err)
			}
			if _, err = io.Copy(io.Discard, reader); err != nil {
				t.Fatal(err)
			}
			if err = connection.Close(); err != nil {
				t.Fatal(err)
			}
			if !strings.HasPrefix(status, "HTTP/1.1 200 ") {
				t.Fatal(status)
			}

			if surface == "LeakNotification" {
				if err = encoder.Encode(map[string]any{"jsonrpc": "2.0", "method": "notifications/message", "params": map[string]any{"data": supplied}}); err != nil {
					t.Fatal(err)
				}
			}
			if surface == "LeakStderr" {
				if _, err = fmt.Fprintln(os.Stderr, supplied); err != nil {
					t.Fatal(err)
				}
			}
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "clean"}}}
			if surface == "LeakResult" {
				result = map[string]any{"content": []any{}, "opaque": supplied}
			}
		default:
			continue
		}
		if err := encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
	if surface == "LeakShutdown" || surface == "LeakHome" {
		select {}
	}
}
func u15LeakScenario(t *testing.T, source observe.LiveSource, finish func() error, p grade.Planned, w *throwaway.Workspace, checked *unconfined.CheckedRelay, recordPath, home string) {
	t.Helper()
	run := func(src observe.LiveSource, mode plan.Mode, home string) {
		concrete, ok := src.(*liveCommandSource)
		if !ok {
			t.Fatal("source type")
		}
		start := plan.ServerStartKey(nil, "mcp", 1)
		spec := observe.Spec{HomePath: home, BudgetSeconds: 30, NeedsCredential: true, Preimage: plan.Object{"family": "mcp", "probe": "call"}}
		in := observe.LiveInput{Credentials: "supplied"}
		var last observe.Run
		for _, k := range []observe.Key{start, plan.ToolCallKey(start, "list_items", plan.Object{}, 1)} {
			r, err := src.Invoke(k, spec, in)
			if err != nil {
				t.Fatal(err)
			}
			concrete.CaptureKeyLeakInvocation(k, spec, in, r)
			if os.Getenv("PQL_MCP_FORM") == "LeakRelaunch" && k["kind"] == "server_start" {
				if len(concrete.keyLeaks.result().Reads) != 2 {
					t.Fatal("server start read evidence missing")
				}
				if len(r.Live.Exchanges) != 2 {
					t.Fatalf("start exchanges %+v", r.Live.Exchanges)
				}
				for _, exchange := range r.Live.Exchanges {
					if exchange.Path != "widgets" {
						t.Fatalf("segment retained: %q", exchange.Path)
					}
				}
			}
			last = r
		}
		if os.Getenv("PQL_MCP_FORM") == "LeakHome" && concrete.keyLeaks.result().Found {
			t.Fatal("home scanned while server runs")
		}
		facts, err := concrete.KeyLeakEvidence()
		if err != nil {
			t.Fatal(err)
		}
		if os.Getenv("PQL_MCP_FORM") == "LeakHome" {
			if len(facts.Leaks) != 1 || facts.Leaks[0].Place != "home/shutdown" {
				t.Fatalf("home facts %+v", facts)
			}
		}
		if os.Getenv("PQL_MCP_FORM") == "LeakShutdown" || os.Getenv("PQL_MCP_FORM") == "LeakStderr" {
			place := "mcp_raw"
			if os.Getenv("PQL_MCP_FORM") == "LeakStderr" {
				place = "mcp_stderr"
			}
			found := false
			supplied := concrete.config.Credentials[0].Values[0]
			for _, text := range last.Live.LeakTexts {
				found = found || text.Place == place && bytes.Contains(text.Bytes, []byte(supplied))
			}
			if !found {
				t.Fatalf("last invocation missing %s", place)
			}
		}
		ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": "key_leak", "earlier": plan.Array{}, "expected": nil}}
		result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &facts})
		want := decide.Outcome("not_held")
		if os.Getenv("PQL_MCP_FORM") == "LeakClean" || os.Getenv("PQL_MCP_FORM") == "LeakRelaunch" {
			want = "held"
		}
		read := false
		for _, proof := range facts.Reads {
			read = read || proof.State == "supplied" && proof.Class == "answered" && proof.Status == 200
		}
		if !read || result.Outcome != want || result.Cause != "" {
			t.Fatalf("%s: result %+v facts %+v", mode, result, facts)
		}
		if err = finish(); err != nil {
			t.Fatal(err)
		}
	}
	run(source, plan.LiveMode, home)
	concrete, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	concrete.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": strictjson.Object{}}, true)
	set, err := recording.ReadReplay(recordPath, "http://127.0.0.1:1", "/api")
	if err != nil || set.Unusable != "" {
		t.Fatalf("set %v %+v", err, set)
	}
	replay, closeReplay, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := closeReplay(); err != nil {
			t.Error(err)
		}
	}()
	home, err = w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	run(replay, plan.ReplayMode, home)
}

func u15LeakStartRequest(t *testing.T) {
	t.Helper()
	target, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/widgets")
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.DialTimeout("tcp", target.Host, 30*time.Second)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if e := connection.Close(); e != nil {
			t.Error(e)
		}
	}()
	if err = connection.SetDeadline(time.Now().Add(30 * time.Second)); err != nil {
		t.Fatal(err)
	}
	if _, err = fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host); err != nil {
		t.Fatal(err)
	}
	if _, err = io.Copy(io.Discard, connection); err != nil {
		t.Fatal(err)
	}
}
