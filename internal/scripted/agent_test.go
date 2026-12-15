//go:build scripted || necessity_test

package scripted

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/gatewaywire"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

// The process works only in a directory owned by the parent test.
func TestScriptAgentSubject(t *testing.T) {
	if os.Getenv("PQL_SCRIPT_AGENT_SUBJECT") != "1" {
		return
	}
	if err := scriptSubject(os.Stdin, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Exit(0)
}
func scriptSubject(input io.Reader, output io.Writer) error {
	dec, enc := json.NewDecoder(input), json.NewEncoder(output)
	for {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
			Params struct {
				Name      string          `json:"name"`
				Arguments json.RawMessage `json:"arguments"`
			} `json:"params"`
		}
		if err := dec.Decode(&req); err != nil {
			if errors.Is(err, io.EOF) {
				return nil
			}
			return err
		}
		if req.ID == nil {
			continue
		}
		var result any
		switch req.Method {
		case "initialize":
			result = map[string]any{"protocolVersion": "2025-11-25", "capabilities": map[string]any{"tools": map[string]any{}}, "serverInfo": map[string]string{"name": "synthetic", "version": "1"}}
		case "tools/list":
			result = json.RawMessage(`{"tools":[{"name":"echo","inputSchema":{"type":"object"}},{"name":"denied","inputSchema":{"type":"object"}},{"name":"error","inputSchema":{"type":"object"}},{"name":"gone","inputSchema":{"type":"object"}},{"name":"large","inputSchema":{"type":"object"}},{"name":"hang","inputSchema":{"type":"object"}}]}`)
		case "tools/call":
			if req.Params.Name == "hang" {
				time.Sleep(10 * time.Second)
			}
			if req.Params.Name == "gone" {
				return nil
			}
			text := string(req.Params.Arguments)
			if req.Params.Name == "large" {
				text = strings.Repeat("x", 2048)
			}
			result = map[string]any{"content": []any{map[string]string{"type": "text", "text": text}}, "isError": req.Params.Name == "error"}
		default:
			return fmt.Errorf("unexpected method %s", req.Method)
		}
		if err := enc.Encode(map[string]any{"jsonrpc": "2.0", "id": req.ID, "result": result}); err != nil {
			return err
		}
	}
}

type agentTestLauncher struct{}

func (agentTestLauncher) StartInDirectory(path, dir string, args, env []string, files []*os.File) (*os.Process, error) {
	return os.StartProcess(path, args, &os.ProcAttr{Dir: dir, Env: env, Files: files, Sys: &syscall.SysProcAttr{Setpgid: true}})
}

type agentGateway struct {
	listener   *gateway.Listener
	server     *gateway.Server
	done       chan error
	accepted   chan struct{}
	mu         sync.Mutex
	connection net.Conn
}

func startAgentGateway(t *testing.T) *agentGateway {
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
	options := mcp.Options{Workspace: workspace, Copy: copy, Args: []string{"-test.run=^TestScriptAgentSubject$"}, Launcher: agentTestLauncher{}, Environment: []string{"HOME=" + home, "PQL_SCRIPT_AGENT_SUBJECT=1"}, Revision: "2025-11-25", Budget: func(elapsed time.Duration) (mcp.Timing, error) {
		return mcp.Timing{Elapsed: elapsed, Deadline: 10 * time.Second, Ceiling: 10 * time.Second, OverBudget: elapsed >= 10*time.Second}, nil
	}}
	config := gateway.ServerConfig{FrameBytes: 1 << 20, ResultBytes: 1024, MaxResultSizeChars: 1024, CallBound: time.Second, Forwarded: map[string]int{"echo": 8, "error": 8, "gone": 8, "large": 8, "hang": 1}, RefusalText: "unavailable", SubjectGoneText: "gone", PastBoundText: "bound", ResultTooLargeText: "large", SubjectFaultedText: "faulted", MethodNotFoundText: "method", InvalidRequestText: "invalid", ServerInfo: json.RawMessage(`{"name":"synthetic","version":"1"}`), Masker: livemask.New(nil, nil)}
	server, err := gateway.StartServer(options, config)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := server.Close(); err != nil {
			t.Error(err)
		}
	})
	// Keep Unix socket names within the Darwin sockaddr limit.
	listener, err := gateway.Listen("/tmp", gateway.Config{Token: "synthetic_trial", BuildID: "synthetic_build", Version: 1, FrameBytes: 1 << 20, AcceptTimeout: 10 * time.Second, HelloTimeout: 10 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	g := &agentGateway{listener: listener, server: server, done: make(chan error, 1), accepted: make(chan struct{})}
	go func() {
		c, err := listener.Accept()
		close(g.accepted)
		if err == nil {
			g.mu.Lock()
			g.connection = c
			g.mu.Unlock()
			err = server.Serve("connection_1", c)
		}
		g.done <- err
	}()
	t.Cleanup(func() {
		if err := listener.Close(); err != nil {
			t.Error(err)
		}
		g.mu.Lock()
		if g.connection != nil {
			if err := g.connection.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
				t.Error(err)
			}
		}
		g.mu.Unlock()
		err := <-g.done
		if err != nil && !errors.Is(err, net.ErrClosed) && !errors.Is(err, io.EOF) {
			t.Error(err)
		}
	})
	return g
}
func (g *agentGateway) options() agent.LaunchOptions {
	return agent.LaunchOptions{Launch: 1, Prompt: "find", Socket: g.listener.Path(), Token: "synthetic_trial", BuildID: "synthetic_build", FrameBytes: 1 << 20}
}
func testAgentScript(t *testing.T, edit func(*AgentScript)) *ScriptedAgent {
	t.Helper()
	raw := `{"script_version":"1.0","model":"model-a","sampling":null,"launches":[{"prompt":"find","launch":"ok","session":null,"served_models":["model-a"],"messages":[{"model":null,"calls":[{"name":"echo","arguments":{"n":1}}],"rejected":[],"unsent":[],"omitted":[]}],"end":"result","cost":"0.1","evidence":null}]}`
	script, err := ReadAgentScriptBytes([]byte(raw))
	if err != nil {
		t.Fatal(err)
	}
	if edit != nil {
		edit(script)
	}
	a, err := NewAgent(script)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := a.Stop(); err != nil {
			t.Error(err)
		}
	})
	return a
}
func runAgent(t *testing.T, g *agentGateway, a *ScriptedAgent) (agent.SessionReport, agent.Observations) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	report, err := a.Launch(ctx, g.options())
	if err != nil {
		t.Fatal(err)
	}
	text := "The request below comes from a user of this service. Use the tools available in this session to handle it.\n\nFind café.\r\n  Preserve whitespace.\t"
	observation, err := a.Send(ctx, text)
	if err != nil {
		t.Fatal(err)
	}
	return report, observation
}
func TestAgentTextAndGateway(t *testing.T) {
	g := startAgentGateway(t)
	a := testAgentScript(t, nil)
	report, observation := runAgent(t, g, a)
	const want = "The request below comes from a user of this service. Use the tools available in this session to handle it.\n\nFind café.\r\n  Preserve whitespace.\t"
	if observation.Text != want {
		t.Fatalf("text bytes %q want %q", observation.Text, want)
	}
	if len(report.Servers) != 1 || report.Servers[0].Name != "service" || !slices.Contains(report.Tools, "echo") {
		t.Fatalf("report %+v", report)
	}
	if len(observation.Calls) != 1 || observation.Calls[0].Name != "echo" || string(observation.Calls[0].Reply) != `{"content":[{"text":"{\"n\":1}","type":"text"}],"isError":false}` {
		t.Fatalf("calls %+v", observation.Calls)
	}
	journal := g.server.CallJournal()
	if len(journal) != 1 || journal[0].Tool != "echo" || journal[0].Outcome != "forwarded" {
		t.Fatalf("journal %+v", journal)
	}
}
func TestAgentSampling(t *testing.T) {
	for _, sampling := range []string{`null`, `{}`, `{"temperature":0.25,"seed":9007199254740991,"nested":{"a":[true,null,"x"]}}`} {
		t.Run(fmt.Sprintf("Sampling%d", len(sampling)), func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) { s.Sampling = json.RawMessage(sampling) })
			report, observation := runAgent(t, g, a)
			if string(report.Sampling) != sampling || string(observation.Sampling) != sampling {
				t.Fatalf("sampling report %s observation %s want %s", report.Sampling, observation.Sampling, sampling)
			}
		})
	}
}
func TestAgentSessionFailures(t *testing.T) {
	for _, fault := range []string{"extra_server", "not_connected", "tool_mismatch", "tool_search", "deferred_tools", "extension"} {
		t.Run(fault, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) {
				s.Launches[0].Session = &fault
				s.Launches[0].Messages = []ScriptMessage{}
				s.Launches[0].End = nil
			})
			report, err := a.Launch(context.Background(), g.options())
			var failure *agent.LaunchFailure
			if !errors.As(err, &failure) || failure.Row != "launch_isolation" || failure.Step != 8 {
				t.Fatalf("report %+v failure %v", report, err)
			}
			if len(g.server.CallJournal()) != 0 {
				t.Fatal("session failure sent a call")
			}
			switch fault {
			case "extra_server":
				if len(report.Servers) != 2 {
					t.Fatal(report)
				}
			case "not_connected":
				if report.Servers[0].Status != "failed" {
					t.Fatal(report)
				}
			case "tool_mismatch":
				if !slices.Contains(report.Servers[0].Tools, "not_served") {
					t.Fatal(report)
				}
			case "tool_search":
				if !report.ToolSearch {
					t.Fatal(report)
				}
			case "deferred_tools":
				if !report.DeferredTools {
					t.Fatal(report)
				}
			case "extension":
				if !reflect.DeepEqual(report.Extensions, []string{"plugin"}) {
					t.Fatal(report)
				}
			}
		})
	}
}

// This is an independent two-log oracle for the script's transport behavior.
// Production classification belongs to the collector, not to the agent.
func callLogMismatch(calls []agent.Call, journal []gateway.CallRecord) bool {
	names := map[string]int{}
	for _, call := range calls {
		if !call.Rejected && !call.Unsent {
			names[call.Name]++
		}
	}
	for _, entry := range journal {
		names[entry.Tool]--
	}
	for _, n := range names {
		if n != 0 {
			return true
		}
	}
	return false
}
func TestAgentCallMarkers(t *testing.T) {
	for _, marker := range []string{"ordinary", "omitted", "rejected", "unsent"} {
		t.Run(marker, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) {
				m := &s.Launches[0].Messages[0]
				switch marker {
				case "omitted":
					m.Omitted = []int{0}
				case "rejected":
					m.Rejected = []int{0}
				case "unsent":
					m.Unsent = []int{0}
				}
			})
			_, observation := runAgent(t, g, a)
			journal := g.server.CallJournal()
			wantSent := 1
			if marker == "rejected" || marker == "unsent" {
				wantSent = 0
			}
			wantReported := 1
			if marker == "omitted" {
				wantReported = 0
			}
			if len(journal) != wantSent || len(observation.Calls) != wantReported {
				t.Fatalf("sent %d reported %d want %d %d", len(journal), len(observation.Calls), wantSent, wantReported)
			}
			if callLogMismatch(observation.Calls, journal) != (marker == "omitted") {
				t.Fatalf("wrong mismatch: calls %+v journal %+v", observation.Calls, journal)
			}
			if marker == "rejected" && !observation.Calls[0].Rejected {
				t.Fatal("client rejection lost")
			}
			if marker == "unsent" && !observation.Calls[0].Unsent {
				t.Fatal("unsent marker lost")
			}
			if observation.End != "result" || observation.Cost == nil || *observation.Cost != "0.1" {
				t.Fatalf("mismatch or marker changed end/cost %+v", observation)
			}
		})
	}
}
func TestAgentHarnessEvidence(t *testing.T) {
	for _, evidence := range []string{"model_service", "usage_limit", "transcript_truncated", "transcript_unclassified", "api_retry"} {
		t.Run(evidence, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) { s.Launches[0].Evidence = &evidence })
			_, o := runAgent(t, g, a)
			if !reflect.DeepEqual(o.Evidence, []string{evidence}) {
				t.Fatalf("evidence %v", o.Evidence)
			}
			wantEnd := "result"
			if evidence == "transcript_unclassified" {
				wantEnd = "harness_stop"
			}
			if o.End != wantEnd || o.Cost == nil || *o.Cost != "0.1" {
				t.Fatalf("end/cost %+v", o)
			}
		})
	}
}
func TestAgentEndKinds(t *testing.T) {
	for _, end := range []string{"result", "turn_limit", "dollar_limit", "timeout", "no_result"} {
		t.Run(end, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) { s.Launches[0].End = &end })
			_, o := runAgent(t, g, a)
			if o.End != end {
				t.Fatalf("end %s want %s", o.End, end)
			}
			if end == "timeout" || end == "no_result" {
				if o.Cost != nil {
					t.Fatalf("nonresult cost %v", o.Cost)
				}
			} else if o.Cost == nil || *o.Cost != "0.1" {
				t.Fatal("reported cost lost")
			}
		})
	}
}
func TestAgentSubjectObservations(t *testing.T) {
	for _, row := range []struct{ name, tool, outcome, text string }{
		{"subject_error", "error", "forwarded", `"isError":true`},
		{"subject_gone", "gone", "subject_gone", `gone`},
		{"subject_hang", "hang", "past_bound", `bound`},
		{"subject_faulted", "large", "too_large", `large`},
		{"gateway_refusal", "denied", "refused_outside_forwarded_set", `unavailable`},
		{"model_refusal", "echo", "forwarded", `"isError":false`},
	} {
		t.Run(row.name, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) {
				s.Launches[0].Messages[0].Calls[0].Name = row.tool
				refuses := row.name == "model_refusal"
				s.Launches[0].Messages[0].Refuses = &refuses
			})
			_, o := runAgent(t, g, a)
			journal := g.server.CallJournal()
			if len(journal) != 1 || journal[0].Outcome != row.outcome || !strings.Contains(string(o.Calls[0].Reply), row.text) {
				t.Fatalf("journal %+v calls %+v", journal, o.Calls)
			}
			if row.name == "model_refusal" && !reflect.DeepEqual(o.Refusals, []int{0}) {
				t.Fatalf("refusal messages %v", o.Refusals)
			}
			if o.End != "result" {
				t.Fatal(o.End)
			}
		})
	}
}

func TestAgentArgumentValues(t *testing.T) {
	for i, arguments := range []string{`null`, `[]`, `true`, `"text"`, `1e9999`, `{}`, `{"n":1e9999}`} {
		t.Run(fmt.Sprintf("Value%d", i), func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) { s.Launches[0].Messages[0].Calls[0].Arguments = json.RawMessage(arguments) })
			_, o := runAgent(t, g, a)
			if len(o.Calls) != 1 || string(o.Calls[0].Arguments) != arguments || o.End != "result" {
				t.Fatalf("arguments/end %+v", o)
			}
			if arguments[0] != '{' {
				if len(g.server.CallJournal()) != 0 || !strings.Contains(string(o.Calls[0].RPCError), `"code":-32600`) {
					t.Fatalf("invalid arguments reply %+v journal %+v", o.Calls, g.server.CallJournal())
				}
			} else if len(g.server.CallJournal()) != 1 {
				t.Fatal("object arguments not sent")
			}
		})
	}
}
func TestAgentMessageModels(t *testing.T) {
	g := startAgentGateway(t)
	a := testAgentScript(t, func(s *AgentScript) {
		model := "model-b"
		second := s.Launches[0].Messages[0]
		second.Model = &model
		s.Launches[0].Messages = append(s.Launches[0].Messages, second)
	})
	_, o := runAgent(t, g, a)
	if !reflect.DeepEqual(o.Models, []string{"model-a", "model-b"}) || len(o.Calls) != 2 || o.Calls[1].Message != 1 {
		t.Fatalf("models/calls %+v", o)
	}
}
func TestAgentLaunchSequence(t *testing.T) {
	for _, kind := range []string{"exit", "no_hello", "reconnect", "wrong_prompt", "exhausted"} {
		t.Run(kind, func(t *testing.T) {
			g := startAgentGateway(t)
			a := testAgentScript(t, func(s *AgentScript) {
				switch kind {
				case "wrong_prompt":
					s.Launches[0].Prompt = "other"
				case "exhausted":
				default:
					s.Launches[0].Launch = kind
					s.Launches[0].Messages = []ScriptMessage{}
					s.Launches[0].End = nil
				}
			})
			if kind == "exhausted" {
				a.next = len(a.script.Launches)
			}
			var reconnectDone chan error
			if kind == "reconnect" {
				reconnectDone = make(chan error, 1)
				go func() { <-g.accepted; _, err := g.listener.Accept(); reconnectDone <- err }()
			}
			_, err := a.Launch(context.Background(), g.options())
			var failure *agent.LaunchFailure
			want := "launch_agent"
			if kind == "no_hello" || kind == "reconnect" {
				want = "launch_helper"
			}
			if !errors.As(err, &failure) || failure.Row != want || failure.Launch == nil || *failure.Launch != 1 || failure.Prompt == nil || *failure.Prompt != "find" {
				t.Fatalf("failure %v", err)
			}
			if kind == "reconnect" {
				err = <-reconnectDone
				var reconnect *gateway.HarnessError
				if !errors.As(err, &reconnect) {
					t.Fatalf("second hello not observed: %v", err)
				}
			}
			if kind != "exhausted" && a.next != 1 {
				t.Fatalf("entry consumption %d", a.next)
			}
			if len(g.server.CallJournal()) != 0 {
				t.Fatal("launch failure sent calls")
			}
		})
	}
}

func TestAgentStopDuringMessage(t *testing.T) {
	g := startAgentGateway(t)
	a := testAgentScript(t, func(s *AgentScript) {
		m := &s.Launches[0].Messages[0]
		m.Calls = append(m.Calls, m.Calls[0], m.Calls[0], m.Calls[0])
		m.Rejected = []int{1}
		m.Omitted = []int{2}
		s.Launches[0].Messages = append(s.Launches[0].Messages, *m)
	})
	if _, err := a.Launch(context.Background(), g.options()); err != nil {
		t.Fatal(err)
	}
	// Close the agent-owned transport after launch, while leaving its ready
	// state intact. This models a gateway failure before the first call's reply.
	a.mu.Lock()
	if err := a.conn.Close(); err != nil {
		a.mu.Unlock()
		t.Fatal(err)
	}
	a.mu.Unlock()
	o, err := a.Send(context.Background(), "prompt")
	if err == nil || o.End != "harness_stop" || o.Cost != nil {
		t.Fatalf("stop observations %+v error %v", o, err)
	}
	if len(o.Messages) != 1 || len(o.Calls) != 3 || !o.Calls[0].Unsent || !o.Calls[1].Rejected || o.Calls[1].Unsent || !o.Calls[2].Unsent {
		t.Fatalf("remaining emissions %+v", o)
	}
	if len(g.server.CallJournal()) != 0 {
		t.Fatal("failed transport journaled a call")
	}
	if err := a.Stop(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Fatal(err)
	}
}

func TestAgentReaderStrictJSON(t *testing.T) {
	const control = `{"script_version":"1.0","model":"model-a","sampling":null,"launches":[{"prompt":"find","launch":"ok","session":null,"served_models":["model-a"],"messages":[{"model":null,"calls":[{"name":"echo","arguments":{}}],"rejected":[],"unsent":[],"omitted":[]}],"end":"result","cost":"0.1","evidence":null}]}`
	if _, err := ReadAgentScriptBytes([]byte(control)); err != nil {
		t.Fatal(err)
	}
	args := func(v string) string { return strings.Replace(control, `"arguments":{}`, `"arguments":`+v, 1) }
	atDepth := args(strings.Repeat("[", 57) + "0" + strings.Repeat("]", 57))
	if _, err := ReadAgentScriptBytes([]byte(atDepth)); err != nil {
		t.Fatalf("depth 64 control: %v", err)
	}
	for _, row := range []struct{ name, text string }{
		{"duplicate", strings.Replace(control, `"script_version":"1.0"`, `"script_version":"1.0","script_version":"1.0"`, 1)},
		{"trailing", control + ` {}`},
		{"utf8", args(string([]byte{'"', 255, '"'}))},
		{"depth", args(strings.Repeat("[", 58) + "0" + strings.Repeat("]", 58))},
		{"number_chars", args(`123456789012345678901234567890123`)},
		{"exponent_digits", args(`1e10000`)},
	} {
		t.Run(row.name, func(t *testing.T) {
			_, err := ReadAgentScriptBytes([]byte(row.text))
			var fault *ScriptError
			if !errors.As(err, &fault) || fault.Keyword != "json" {
				t.Fatalf("strict JSON refusal %v", err)
			}
		})
	}
}

// deadlineConnection observes the real socket deadline without changing it.
type deadlineConnection struct {
	net.Conn
	deadlines chan time.Time
}

func (c *deadlineConnection) SetReadDeadline(deadline time.Time) error {
	c.deadlines <- deadline
	return c.Conn.SetReadDeadline(deadline)
}
func TestAgentRPCReadDeadline(t *testing.T) {
	for _, scenario := range []string{"launch", "trial", "shorter_context"} {
		t.Run(scenario, func(t *testing.T) {
			client, peer := net.Pipe()
			defer closeTestConnection(t, client)
			defer closeTestConnection(t, peer)
			observed := &deadlineConnection{Conn: client, deadlines: make(chan time.Time, 1)}
			a := testAgentScript(t, func(*AgentScript) {})
			a.conn = observed
			a.options = agent.LaunchOptions{FrameBytes: 1024}
			start := time.Now()
			done := make(chan error, 1)
			expected := 30 * time.Second
			ctx := context.Background()
			if scenario == "shorter_context" {
				var cancel context.CancelFunc
				ctx, cancel = context.WithTimeout(ctx, 10*time.Second)
				defer cancel()
				expected = 10 * time.Second
			} else if scenario == "trial" {
				expected = 1200 * time.Second
			}
			if scenario == "launch" {
				a.readDeadline = start.Add(30 * time.Second)
				go func() { _, err := a.rpc("tools/list", json.RawMessage(`{}`)); done <- err }()
			} else {
				a.current = &a.script.Launches[0]
				go func() { _, err := a.Send(ctx, "prompt"); done <- err }()
			}
			if _, err := gatewaywire.ReadFrame(peer, 1024); err != nil {
				t.Fatal(err)
			}
			select {
			case deadline := <-observed.deadlines:
				if delta := deadline.Sub(start); delta < expected-time.Second || delta > expected+time.Second {
					t.Errorf("read deadline = %v, want %v", delta, expected)
				}
			case <-time.After(time.Second):
				t.Error("stalled gateway read has no deadline")
			}
			if err := peer.Close(); err != nil {
				t.Fatal(err)
			}
			if err := <-done; !errors.Is(err, io.EOF) {
				t.Fatalf("stalled peer close: %v", err)
			}
		})
	}
}

func closeTestConnection(t *testing.T, c net.Conn) {
	t.Helper()
	if err := c.Close(); err != nil && !errors.Is(err, net.ErrClosed) {
		t.Error(err)
	}
}
