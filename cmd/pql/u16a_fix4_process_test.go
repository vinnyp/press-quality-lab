package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func u16aFix4CLI(t *testing.T, source observe.LiveSource, close func() error, p grade.Planned, w *throwaway.Workspace, checked *unconfined.CheckedRelay, recordPath, home string) {
	t.Helper()
	own, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	key := observe.Key(plan.LiveStepKey(plan.Object(p.Subject), "book", "write", 1, plan.Array{"write", "--grade={PER_GRADE}"}))
	spec := observe.Spec{HomePath: home, BudgetSeconds: 30, Preimage: plan.Object{"family": nil, "invocation": plan.Object{"words": plan.Array{"write"}}}}
	first, err := source.Invoke(key, spec, observe.LiveInput{})
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^--grade=pql-[0-9a-f]{32}$`).Match(first.Stdout) {
		t.Fatalf("writer arguments %q", first.Stdout)
	}
	value := strings.TrimPrefix(string(first.Stdout), "--grade=")
	secondKey := observe.Key(plan.LiveStepKey(plan.Object(p.Subject), "book", "repeat", 2, plan.Array{"write", "--grade={PER_GRADE}"}))
	second, err := source.Invoke(secondKey, spec, observe.LiveInput{})
	if err != nil || string(second.Stdout) != string(first.Stdout) {
		t.Fatalf("repeat %q %v", second.Stdout, err)
	}
	if liveArray(key["words"])[1] != "--grade={PER_GRADE}" {
		t.Fatal("identity changed")
	}
	found := false
	for _, v := range first.Live.PerGrade {
		found = found || v == value
	}
	if !found {
		t.Fatalf("request policy %+v", first.Live.PerGrade)
	}
	feed, err := own.computationFeed([]observe.Invocation{{Key: observe.Key{"step": "write"}, Run: observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Class: "answered", Status: 200, Method: "GET", Path: "/" + value, ResponseBody: []byte(value)}}}}}})
	if err != nil || !strings.Contains(string(feed), `"path":"{PER_GRADE}"`) || !strings.Contains(string(feed), `"body":"{PER_GRADE}"`) {
		t.Fatalf("feed %s %v", feed, err)
	}
	facts, ok := strictjson.Read(own.recordingFacts(), strictjson.Bounds{Bytes: 1 << 20, Depth: 100, NumberChars: 100, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatal("facts JSON")
	}
	entries := liveArray(liveObject(facts)["per_grade"])
	found = false
	for _, entry := range entries {
		o := liveObject(entry)
		if liveArray(liveObject(o["invocation"])["words"]) != nil && o["value"] == value {
			found = true
		}
	}
	if !found {
		t.Fatalf("facts %s", own.recordingFacts())
	}
	// A second grade draws a different value, even with the same writer identity.
	fresh, finish, err := newLiveCommandSource(commandOptions{Mode: "live", Seams: []string{"origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(os.Getenv("PQL_MCP_API"), "http://")}}, p, w, record.NewMasker(nil, nil), checked)
	if err != nil {
		t.Fatal(err)
	}
	freshRun, invokeErr := fresh.Invoke(key, spec, observe.LiveInput{})
	finishErr := finish()
	if invokeErr != nil || finishErr != nil || string(freshRun.Stdout) == string(first.Stdout) || !regexp.MustCompile(`^--grade=pql-[0-9a-f]{32}$`).Match(freshRun.Stdout) {
		t.Fatalf("fresh %q %v %v", freshRun.Stdout, invokeErr, finishErr)
	}
	if err := close(); err != nil {
		t.Fatal(err)
	}
	own.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": strictjson.Object{}}, true)
	set, err := recording.ReadReplay(recordPath, "http://127.0.0.1:1", "/api")
	if err != nil || set.Unusable != "" {
		t.Fatalf("set %+v %v", set, err)
	}
	replay, end, err := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := end(); err != nil {
			t.Error(err)
		}
	})
	replayRun, err := replay.Invoke(key, spec, observe.LiveInput{})
	if err != nil || string(replayRun.Stdout) != string(first.Stdout) {
		t.Fatalf("replay %q %v", replayRun.Stdout, err)
	}
}

func u16aFix4CoveredProcess(t *testing.T, source observe.LiveSource, home string, live plan.Object) {
	t.Helper()
	start := plan.ServerStartKey("book", nil, 1)
	sub := plan.Object{"live": live, "commands": plan.Array{}, "runbooks": plan.Array{}}
	steps := plan.Array{}
	checks := []plan.Check{}
	book := plan.Runbook{}
	for i, name := range []string{"first", "second"} {
		key := plan.ToolCallKey(start, "get_item", plan.Object{}, i+1)
		earlier := plan.Array{}
		if i == 1 {
			earlier = plan.Array{"first"}
		}
		checks = append(checks, plan.Check{ID: name, Mode: plan.LiveMode, Subject: sub, Keys: []plan.Object{key}, Preimage: plan.Object{"family": nil, "probe": nil, "earlier": earlier, "runbook": "book", "step": name, "predicate": "stdout_contains", "expected": plan.Object{"literal": "called"}, "invocation": plan.Object{"tool": "get_item"}, "budget_seconds": strictjson.Number("30"), "parameters": plan.Object{"exit_codes": nil}}})
		book.Steps = append(book.Steps, plan.Step{Key: key, BudgetSeconds: strictjson.Number("30"), Required: []int{i}})
		steps = append(steps, plan.Object{"name": name, "call": plan.Object{"tool": "get_item"}})
	}
	live["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": steps}}
	got, err := collect.CollectLive(plan.Plan{Checks: checks, Runbooks: []plan.Runbook{book}}, source, collect.Options{RunDirectory: home})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0].Result.Cause != "remote_failed" || got[1].Result.Reason != "earlier_step_failed" {
		t.Fatalf("results %+v", got)
	}
	for i, ch := range got {
		found := false
		for _, inv := range ch.Invocations {
			if inv.Key["kind"] == "tool_call" && strings.Contains(string(inv.Run.Stdout), "called") {
				found = true
			}
		}
		if !found {
			t.Fatalf("step %d call absent %+v", i, ch)
		}
	}
}

func TestU16aFix4StartServer(t *testing.T) {
	if os.Getenv("LIVE_SUBJECT_BASE_URL") == "" {
		t.Skip("subprocess fixture")
	}
	scanner := bufio.NewScanner(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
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
			target, err := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/widgets")
			if err != nil {
				t.Fatal(err)
			}
			conn, err := net.Dial("tcp", target.Host)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = fmt.Fprintf(conn, "GET %s HTTP/1.1\r\nHost: %s\r\nX-API-Key: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host, os.Getenv("LIVE_SUBJECT_API_KEY")); err != nil {
				t.Fatal(err)
			}
			if _, err = io.Copy(io.Discard, conn); err != nil {
				t.Fatal(err)
			}
			if err = conn.Close(); err != nil {
				t.Fatal(err)
			}
			result = map[string]any{"supportedVersions": []string{"2026-07-28"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "get_item"}}}
		case "tools/call":
			result = map[string]any{"content": []any{map[string]any{"type": "text", "text": "called"}}}
		default:
			continue
		}
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if err := scanner.Err(); err != nil {
		t.Fatal(err)
	}
}
