package main

import (
	"bufio"
	"encoding/json"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLiveMCPScenario(t *testing.T) {
	if os.Getenv("PQL_MCP_SUBJECT") == "" {
		t.Skip("subprocess fixture")
	}
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := w.EndGroups(os.Stderr); e != nil {
			t.Error(e)
		}
		if e := w.Remove(); e != nil {
			t.Error(e)
		}
	})
	binary := os.Getenv("PQL_MCP_SUBJECT")
	if os.Getenv("PQL_MCP_FORM") == "CLIWriter" {
		binary = filepath.Join(t.TempDir(), "writer")
		if err := testexecfile.WriteFile(binary, []byte("#!/bin/sh\nprintf '%s' \"$2\"\n"), 0700); err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("PQL_MCP_FORM") == "CoveredStart" || os.Getenv("PQL_MCP_FORM") == "ReplayMaskedStart" {
		binary, err = os.Executable()
		if err != nil {
			t.Fatal(err)
		}
	}
	if os.Getenv("PQL_MCP_FORM") == "ForcedEnv" || strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "Leak") {
		binary, err = os.Executable()
		if err != nil {
			t.Fatal(err)
		}
	}
	if strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "U15G") {
		binary = u15gServerScript(t, os.Getenv("PQL_MCP_FORM"))
	}
	copy, err := w.StageLive(binary, true, filepath.Dir(binary))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	tools := strictjson.Array{}
	for _, name := range []string{"list_items", "get_item", "search_items", "create_item"} {
		tools = append(tools, strictjson.Object{"name": name, "needs_credential": true, "budget_seconds": strictjson.Number("30"), "calls": strictjson.Object{"min": strictjson.Number("1"), "max": strictjson.Number("20")}})
	}
	live := strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/api", "base_url": strictjson.Object{"env": "LIVE_SUBJECT_BASE_URL"}, "env": strictjson.Object{}, "credentials": strictjson.Array{configCredential("LIVE_SUBJECT_API_KEY", "header", "X-API-Key")}, "mcp": strictjson.Object{"args": strictjson.Array{"mcp"}, "revision": "2026-07-28", "start_budget_seconds": strictjson.Number("30"), "calls_per_start": strictjson.Object{"max": strictjson.Number("2")}, "tools": tools}}
	if os.Getenv("PQL_MCP_FORM") == "LeakRelaunch" || os.Getenv("PQL_MCP_FORM") == "Relaunch" || os.Getenv("PQL_MCP_FORM") == "U15GCopyRelaunch" || os.Getenv("PQL_MCP_FORM") == "U15GExecRelaunch" {
		liveObject(live["mcp"])["revision"] = nil
	}
	if strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "Leak") {
		liveObject(live["mcp"])["args"] = strictjson.Array{"-test.run=^TestU15LeakServer$"}
		live["env"] = strictjson.Object{"SYNTH_LEAK_SURFACE": os.Getenv("PQL_MCP_FORM")}
	}
	if os.Getenv("PQL_MCP_FORM") == "ForcedEnv" {
		liveObject(live["mcp"])["args"] = strictjson.Array{"-test.run=^TestForcedBudgetEnvironmentServer$"}
	}
	if os.Getenv("PQL_MCP_FORM") == "Authored" {
		live["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"list"}, "needs_credential": true, "calls": strictjson.Object{"max": strictjson.Number("20")}}}
		live["runbooks"] = strictjson.Array{strictjson.Object{"name": "authored", "steps": strictjson.Array{strictjson.Object{"call": strictjson.Object{"tool": "get_item"}}}}}
	}
	if os.Getenv("PQL_MCP_FORM") == "CLIWriter" {
		live["commands"] = strictjson.Array{strictjson.Object{"words": strictjson.Array{"write"}, "per_grade_arg": strictjson.Object{"flag": "--grade"}, "calls": strictjson.Object{"max": strictjson.Number("1")}}}
	}
	if os.Getenv("PQL_MCP_FORM") == "CoveredStart" {
		liveObject(live["mcp"])["args"] = strictjson.Array{"-test.run=^TestU16aFix4StartServer$"}
	}
	if os.Getenv("PQL_MCP_FORM") == "ReplayMaskedStart" {
		liveObject(live["mcp"])["args"] = strictjson.Array{"-test.run=^TestReplayMaskStartServer$"}
	}
	p := grade.Planned{Plan: plan.Plan{Scopes: []rulebook.Scope{rulebook.ConformanceScope}}, SubjectFileDigest: strings.Repeat("a", 64), LiveBinary: copy, LiveBindings: map[string]string{"LIVE_SUBJECT_API_KEY": os.Getenv("PQL_MCP_VALUE")}, Subject: subject.File{"live": live}}
	p.Binary.Digest = fmt.Sprintf("%x", copy.Sum)
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	if os.Getenv("PQL_MCP_FORM") == "ReplayMaskedStart" {
		replayMaskedStartScenario(t, p, w, checked, home)
		return
	}
	recordPath := filepath.Join(t.TempDir(), "set")
	source, close, err := newLiveCommandSource(commandOptions{RecordTo: recordPath, Mode: "live", Seams: []string{"origin-map=http://127.0.0.1:1=" + strings.TrimPrefix(os.Getenv("PQL_MCP_API"), "http://")}}, p, w, record.NewMasker(nil, nil), checked)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if e := close(); e != nil {
			t.Error(e)
		}
	})
	if os.Getenv("PQL_MCP_FORM") == "CLIWriter" {
		u16aFix4CLI(t, source, close, p, w, checked, recordPath, home)
		return
	}
	if os.Getenv("PQL_MCP_FORM") == "CoveredStart" {
		u16aFix4CoveredProcess(t, source, home, live)
		return
	}
	if strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "U15G") {
		u15gScenario(t, source, home)
		return
	}
	if strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "Leak") {
		u15LeakScenario(t, source, close, p, w, checked, recordPath, home)
		return
	}
	if strings.HasPrefix(os.Getenv("PQL_MCP_FORM"), "Forced") {
		forcedBudgetScenario(t, source, close, p, w, checked, recordPath)
		close = func() error { return nil }
		return
	}
	start := plan.ServerStartKey(nil, "mcp", 1)
	spec := observe.Spec{HomePath: home, BudgetSeconds: 30, NeedsCredential: true, Preimage: plan.Object{"family": "mcp", "probe": "call"}}
	in := observe.LiveInput{Credentials: "supplied"}
	var r observe.Run
	authored := os.Getenv("PQL_MCP_FORM") == "Authored"
	if authored {
		start = plan.ServerStartKey("authored", nil, 1)
		spec.Preimage = plan.Object{"family": nil, "budget_seconds": strictjson.Number("7")}
		spec.BudgetSeconds = 7
		own, ok := source.(*liveCommandSource)
		if !ok {
			t.Fatal("source type")
		}
		if len(own.mcpSessions) != 0 {
			t.Fatal("server started before first call")
		}
	} else {
		r, err = source.Invoke(start, spec, in)
		if err != nil {
			t.Fatal(err)
		}
		if r.Live == nil || r.Live.MCP == nil || r.Live.MCP.Kind != "result" || len(r.Live.MCP.Names) != 4 {
			t.Fatalf("start %+v %v", r.Live, err)
		}
	}
	for i, args := range []plan.Object{{"id": "a"}, {}, {"id": "a"}} {
		key := plan.ToolCallKey(start, "get_item", args, i+1)
		r, err = source.Invoke(key, spec, in)
		if err != nil {
			t.Fatal(err)
		}
		want := "result"
		if i == 1 || os.Getenv("PQL_MCP_FORM") == "Remote503" {
			want = "error_result"
		}
		if authored {
			u16aAssertAuthoredCall(t, r, want, i)
			own, ok := source.(*liveCommandSource)
			if !ok {
				t.Fatal("source type")
			}
			if len(own.mcpSessions) != 1 {
				t.Fatal("server restarted across calls")
			}
		}
		if r.Live == nil || r.Live.MCP == nil || r.Live.MCP.Kind != want {
			t.Fatalf("call %d %+v", i, r.Live)
		}
		if i != 1 && os.Getenv("PQL_MCP_FORM") == "Remote503" {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "call", "expected": nil, "earlier": plan.Array{}}}
			result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: r}}})
			if result.Outcome != decide.NotObserved || result.Cause != "remote_failed" {
				t.Fatalf("LAE18 call %d: %+v facts=%+v exchanges=%+v", i, result, r.Live.MCP, r.Live.Exchanges)
			}
		}
		if authored && i == 0 {
			u16aAuthoredMiddle(t, source, p, start, spec, in)
		}
		if i != 1 && len(r.Live.Exchanges) == 0 {
			t.Fatal("tool API exchange lost")
		}
	}
	if os.Getenv("PQL_MCP_FORM") == "Good" {
		liveSource, ok := source.(*liveCommandSource)
		if !ok {
			t.Fatal("source type")
		}
		u15UnattributedStarts(t, liveSource, spec, in, w)
	}
	if os.Getenv("PQL_MCP_FORM") == "Oversize" {
		key := plan.ToolCallKey(start, "list_items", plan.Object{}, 4)
		run, e := source.Invoke(key, spec, in)
		if e != nil {
			t.Fatal(e)
		}
		ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "bounding", "parameters": plan.Object{"bound": strictjson.Number("100")}, "expected": nil, "earlier": plan.Array{}}}
		result := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
		if result.Outcome != decide.NotObserved || result.Cause != "result_cut" {
			t.Fatalf("cut bounding: %+v", result)
		}
	}
	if err = close(); err != nil {
		t.Fatal(err)
	}
	close = func() error { return nil }
	liveSource, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	liveSource.FinishRecording(strictjson.Object{"evidence": strictjson.Array{}}, strictjson.Object{"summary": strictjson.Object{}}, true)
	set, e := recording.ReadReplay(recordPath, "http://127.0.0.1:1", "/api")
	if e != nil || set.Unusable != "" {
		t.Fatalf("recording %v %+v", e, set)
	}
	replay, finish, e := newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, set)
	if e != nil {
		t.Fatal(e)
	}
	t.Cleanup(func() {
		if e := finish(); e != nil {
			t.Error(e)
		}
	})
	home, e = w.LiveHome("")
	if e != nil {
		t.Fatal(e)
	}
	spec.HomePath = home
	for i, args := range []plan.Object{{"id": "a"}, {}, {"id": "a"}} {
		r, e = replay.Invoke(plan.ToolCallKey(start, "get_item", args, i+1), spec, in)
		if e != nil {
			t.Fatal(e)
		}
		want := "result"
		if i == 1 || os.Getenv("PQL_MCP_FORM") == "Remote503" {
			want = "error_result"
		}
		if authored {
			u16aAssertAuthoredCall(t, r, want, i)
		}
		if r.Live.MCP.Kind != want {
			t.Fatalf("replay call %d: %+v exchanges=%+v", i, r.Live.MCP, r.Live.Exchanges)
		}
		if authored && i == 0 {
			u16aAuthoredMiddle(t, replay, p, start, spec, in)
		}
		for _, x := range r.Live.Exchanges {
			if x.Class == "unmatched" {
				t.Fatal("replay lost recorded tool exchange")
			}
		}
	}

}

// TestForcedBudgetEnvironmentServer is a test-only MCP server. The parent owns
// its home and process lifetime; no helper cleanup is needed after termination.
func TestForcedBudgetEnvironmentServer(t *testing.T) {
	if os.Getenv("LIVE_SUBJECT_BASE_URL") == "" {
		t.Skip("subprocess fixture")
	}
	marker, err := os.OpenFile("started", os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0600)
	if err != nil {
		t.Fatal(err)
	}
	if err = marker.Close(); err != nil {
		t.Fatal(err)
	}
	scanner := bufio.NewScanner(os.Stdin)
	encoder := json.NewEncoder(os.Stdout)
	for scanner.Scan() {
		var req struct {
			ID     any    `json:"id"`
			Method string `json:"method"`
		}
		if err = json.Unmarshal(scanner.Bytes(), &req); err != nil {
			t.Fatal(err)
		}
		var result any
		switch req.Method {
		case "server/discover":
			result = map[string]any{"supportedVersions": []string{"2026-07-28"}}
		case "tools/list":
			result = map[string]any{"tools": []any{map[string]any{"name": "list_items"}}}
		case "tools/call":
			target, e := url.Parse(os.Getenv("LIVE_SUBJECT_BASE_URL") + "/widgets")
			if e != nil {
				t.Fatal(e)
			}
			connection, e := net.Dial("tcp", target.Host)
			if e != nil {
				t.Fatal(e)
			}
			if _, e = fmt.Fprintf(connection, "GET %s HTTP/1.1\r\nHost: %s\r\nX-API-Key: %s\r\nConnection: close\r\n\r\n", target.RequestURI(), target.Host, os.Getenv("LIVE_SUBJECT_API_KEY")); e != nil {
				t.Fatal(e)
			}
			reader := bufio.NewReader(connection)
			status, e := reader.ReadString('\n')
			if e != nil {
				t.Fatal(e)
			}
			if _, e = io.Copy(io.Discard, reader); e != nil {
				t.Fatal(e)
			}
			if e = connection.Close(); e != nil {
				t.Fatal(e)
			}
			if !strings.HasPrefix(status, "HTTP/1.1 200 ") {
				t.Fatal(status)
			}
			data := map[string]any{"records": []int{1, 2, 3}, "truncated": false}
			switch os.Getenv("OUTPUT_LIMIT") {
			case "":
			case "2":
				data["records"] = []int{1}
				data["truncated"] = true
			default:
				t.Fatal("budget was not decimal digits")
			}
			result = map[string]any{"structuredContent": data, "content": []any{}}
		default:
			continue
		}
		if err = encoder.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			t.Fatal(err)
		}
	}
	if err = scanner.Err(); err != nil {
		t.Fatal(err)
	}
}

func u15gServerScript(t *testing.T, variant string) string {
	t.Helper()
	script := "#!/bin/sh\n"
	switch variant {
	case "U15GExecFail":
		script = "#!/missing_synthetic_interpreter\n"
	case "U15GExecRelaunch":
		interpreter := filepath.Join(t.TempDir(), "interpreter")
		if err := os.Symlink("/bin/sh", interpreter); err != nil {
			t.Fatal(err)
		}
		script = "#!" + interpreter + "\nread opening\nrm -- '" + interpreter + "'\nexit 0\n"
	case "U15GCopyRelaunch":
		script += "read opening\nchmod u+w \"$0\"\nprintf '#changed\\n' >> \"$0\"\nexit 0\n"
	default:
		tool := `{"name":"y","Name":"x"}`
		if variant == "U15GMissingName" {
			tool = `{"Name":"x"}`
		}
		if variant == "U15GNonstringName" {
			tool = `{"name":7}`
		}
		revision := "2026-07-28"
		if variant == "U15GForcedHandshake" {
			revision = "unsupported"
		}
		script += "read opening\nprintf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":1,\"result\":{\"protocolVersion\":\"" + revision + "\"}}'\nread listing\nprintf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"tools\":[" + tool + "]}}'\nread teardown\n"
	}
	path := filepath.Join(t.TempDir(), "server")
	if err := testexecfile.WriteFile(path, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	return path
}

func u15gScenario(t *testing.T, source observe.LiveSource, home string) {
	t.Helper()
	variant := os.Getenv("PQL_MCP_FORM")
	start := plan.ServerStartKey(nil, "mcp", 1)
	spec := observe.Spec{HomePath: home, BudgetSeconds: 30, Preimage: plan.Object{"family": "mcp", "probe": "listing"}}
	if variant == "U15GForcedHandshake" {
		spec.Preimage["probe"] = "forced_budget"
	}
	for _, key := range []observe.Key{start, plan.ToolCallKey(start, "get_item", plan.Object{}, 1)} {
		if variant == "U15GNames" || variant == "U15GMissingName" || variant == "U15GNonstringName" {
			if key["kind"] != "server_start" {
				continue
			}
		}
		run, err := source.Invoke(key, spec, observe.LiveInput{})
		if err != nil {
			t.Fatal(err)
		}
		switch variant {
		case "U15GExecFail", "U15GExecRelaunch":
			if run.Live == nil || !run.Live.CouldNotStart {
				t.Fatalf("could not start lost: %+v", run)
			}
		case "U15GCopyRelaunch":
			if !run.CopyChanged || run.Live != nil {
				t.Fatalf("copy change lost: %+v", run)
			}
		case "U15GNames":
			if run.Live == nil || len(run.Live.MCP.Names) != 1 || run.Live.MCP.Names[0] != "y" {
				t.Fatalf("exact name lost: %+v", run.Live)
			}
		case "U15GMissingName", "U15GNonstringName":
			if run.Live == nil || !run.Live.MCP.NamelessEntry || run.Live.MCP.Faulted {
				t.Fatalf("nameless entry not told from a protocol fault: %+v", run.Live)
			}
		case "U15GForcedHandshake":
			if key["kind"] == "server_start" {
				continue
			}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "expected": nil, "earlier": plan.Array{}}}
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
			if got.Outcome != decide.NotObserved || got.Reason != "precondition_unmet" || got.Cause != "mcp_server_ended" {
				t.Fatalf("%+v", got)
			}
		}
	}
}

// Exercise refusal propagation through later real tool calls, including a clean
// start that was not named by either attribution field.
func u15UnattributedStarts(t *testing.T, source *liveCommandSource, spec observe.Spec, in observe.LiveInput, w *throwaway.Workspace) {
	t.Helper()
	for index, rule := range []string{"QL29", "QL34"} {
		t.Run("Unattributed"+rule, func(t *testing.T) {
			starts := []plan.Object{plan.ServerStartKey(nil, "mcp", 10+index*3), plan.ServerStartKey(nil, "mcp", 11+index*3), plan.ServerStartKey(nil, "mcp", 12+index*3)}
			for _, start := range starts {
				home, err := w.LiveHome("")
				if err != nil {
					t.Fatal(err)
				}
				spec.HomePath = home
				run, err := source.Invoke(start, spec, in)
				if err != nil || run.Live == nil || run.Live.MCP == nil || run.Live.MCP.Kind != "result" {
					t.Fatalf("start: %+v %v", run, err)
				}
			}
			frame := &relaywire.Refusal{Record: learnedJSON(t, map[string]any{"rule": rule, "status": 400, "incomplete": false, "Server": mcpID(starts[0]), "Running": []string{mcpID(starts[1])}, "request": map[string]any{"method": "GET", "target": "/outside", "headers": map[string][]string{}, "body": []byte{}}})}
			if err := source.Observe(frame); err != nil {
				t.Fatal(err)
			}
			if err := source.Refusal(frame, unconfined.RelayRefusalContext{}); err != nil {
				t.Fatal(err)
			}
			for i, start := range starts {
				for occurrence := 1; occurrence <= 2; occurrence++ {
					key := plan.ToolCallKey(start, "get_item", plan.Object{"id": "a"}, occurrence)
					run, err := source.Invoke(key, spec, in)
					if err != nil || run.Live == nil || run.Live.MCP == nil || run.Live.MCP.Kind != "result" {
						t.Fatalf("call: %+v %v", run, err)
					}
					if run.Live.Unattributed != (i < 2) {
						t.Fatalf("start %d call %d: Unattributed=%v", i, occurrence, run.Live.Unattributed)
					}
				}
			}
		})
	}
}

func u16aAssertAuthoredCall(t *testing.T, run observe.Run, kind string, position int) {
	if run.Live.Unattributed != (position > 0) {
		t.Fatalf("between call refusal: %+v", run.Live)
	}
	t.Helper()
	if run.Live.Timing.Budget != 7*time.Second {
		t.Fatalf("authored budget %s", run.Live.Timing.Budget)
	}
	code := 0
	if kind == "error_result" {
		code = 1
	}
	if run.End.Code != code || string(run.Stdout) != string(run.Live.MCP.Content) || run.StdoutSeen != int64(len(run.Stdout)) || len(run.Stderr) != 0 || run.StderrSeen != 0 {
		t.Fatalf("authored streams %+v", run)
	}
}

func u16aAuthoredMiddle(t *testing.T, source observe.LiveSource, p grade.Planned, start plan.Object, spec observe.Spec, in observe.LiveInput) {
	t.Helper()
	key := plan.LiveStepKey(plan.Object(p.Subject), "authored", "middle", 2, plan.Array{"list"})
	own := spec
	own.Preimage = plan.Object{"family": nil, "budget_seconds": strictjson.Number("7"), "invocation": plan.Object{"words": plan.Array{"list"}, "args": plan.Array{}}}
	run, err := source.Invoke(key, own, in)
	if err != nil || run.End.Code != 0 || len(run.Stdout) == 0 {
		t.Fatalf("middle CLI run %+v %v", run, err)
	}
	command, ok := source.(*liveCommandSource)
	if !ok {
		t.Fatal("source type")
	}
	session := command.mcpSessions[mcpID(start)]
	if session == nil {
		t.Fatal("server absent between calls")
	}

	address, err := url.Parse(session.base)
	if err != nil {
		t.Fatal(err)
	}
	connection, err := net.Dial("tcp", address.Host)
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := connection.Close(); err != nil {
			t.Error(err)
		}
	}()
	if deadline, ok := t.Deadline(); ok {
		if err := connection.SetDeadline(deadline); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := fmt.Fprintf(connection, "GET %s/widgets HTTP/1.1\r\nHost: %s\r\nConnection: close\r\n\r\n", address.EscapedPath(), address.Host); err != nil {
		t.Fatal(err)
	}
	status, err := bufio.NewReader(connection).ReadString('\n')
	if err != nil || !strings.HasPrefix(status, "HTTP/1.1 409 ") {
		t.Fatalf("between call request %q %v", status, err)
	}

}
