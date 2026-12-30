package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/recording"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/subject"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"io/fs"
	"slices"
	"strings"
)

// The subprocess owns no temporary paths. Its configuration selects behavior;
// neither the engine nor the relay receives a new seam.
func liveFaultRelayHelper() {
	r := relaywire.NewReader(os.Stdin, 8<<20)
	f, err := r.Read()
	if err != nil {
		os.Exit(91)
	}
	c, ok := f.(*relaywire.Config)
	if !ok {
		os.Exit(92)
	}
	w := relaywire.NewWriter(os.Stdout, 8<<20)
	write := func(f relaywire.Frame) {
		if w.Write(f) != nil {
			os.Exit(93)
		}
	}
	write(&relaywire.Ready{Port: 12345})
	marker := strings.TrimPrefix(c.BasePath, "/open_ready")
	if strings.HasPrefix(c.BasePath, "/open_ready/") {
		c.BasePath = "/open_ready"
	}
	opens := 0
	for {
		f, err = r.Read()
		if errors.Is(err, io.EOF) {
			if c.BasePath == "/stop" {
				os.Exit(94)
			}
			write(&relaywire.Final{})
			return
		}
		if err != nil {
			os.Exit(95)
		}
		switch f := f.(type) {
		case *relaywire.EngineRequest:
			if strings.HasPrefix(c.BasePath, "/trial_") && strings.HasPrefix(f.ID, "trial:") {
				cause := "synthetic report failure"
				if c.BasePath == "/trial_bound" {
					cause = "recording_bound"
				}
				write(&relaywire.Fault{Invocation: f.ID, Cause: cause})
			}
			write(&relaywire.EngineResult{ID: f.ID, Handled: true})
		case *relaywire.Open:
			opens++
			if c.BasePath == "/mcp_relaunch" {
				write(&relaywire.Exchange{Invocation: f.Invocation, Position: int64(opens), Class: "answered", Request: json.RawMessage(fmt.Sprintf(`{"method":"GET","target":"/%s/%s/widgets","headers":{},"body":""}`, c.Prefix, f.Segment)), Response: json.RawMessage(`{"status":200,"headers":{},"body":""}`), Attribution: json.RawMessage(`{"closed":"completed","credentials":[]}`), Timing: json.RawMessage(`{"start":0,"end":0}`)})
				if opens == 1 {
					write(&relaywire.Fault{Invocation: f.Invocation, Cause: "synthetic_handover"})
				}
				write(&relaywire.EngineResult{ID: f.Acknowledge, Handled: true})
			}
			if c.BasePath == "/open_ready" {
				// Keep the segment unavailable long enough for an unordered CLI
				// launch to finish. Publish the marker before acknowledging.
				time.Sleep(2 * time.Second)
				if err := os.WriteFile(marker, []byte("ready"), 0600); err != nil {
					os.Exit(97)
				}
			}
			if c.BasePath != "/end" && c.BasePath != "/noack" && c.BasePath != "/mcp_relaunch" && f.Acknowledge != "" {
				write(&relaywire.EngineResult{ID: f.Acknowledge, Handled: true})
			}
			switch c.BasePath {
			case "/replay_missing_match", "/replay_unknown_match":
				attr := json.RawMessage(`{"closed":"completed","credentials":[]}`)
				if c.BasePath == "/replay_unknown_match" {
					attr = json.RawMessage(`{"closed":"completed","credentials":[],"replay_match":"unknown"}`)
				}
				write(&relaywire.Exchange{Invocation: f.Invocation, Position: 1, Class: "answered", Request: json.RawMessage(`{"method":"GET","target":"items","body":null}`), Response: json.RawMessage(`{"status":200,"body":null}`), Timing: json.RawMessage(`{"start":0,"end":0}`), Attribution: attr})
			case "/end_after_ack":
				time.Sleep(100 * time.Millisecond)
				os.Exit(96)
			case "/end":
				os.Exit(96)
			case "/scoped":
				if opens == 1 {
					write(&relaywire.Fault{Invocation: f.Invocation, Cause: "synthetic_handover"})
				}
			case "/unscoped":
				if opens == 1 {
					write(&relaywire.Fault{Cause: "synthetic_handover"})
				}
			}
		case *relaywire.Close:
			if c.BasePath != "/hang" {
				closed := &relaywire.Closed{Invocation: f.Invocation, Segment: f.Segment, Window: f.Window}
				if (c.BasePath == "/scoped" || c.BasePath == "/mcp_relaunch") && opens == 1 {
					closed.Error = "synthetic_handover"
				}
				if strings.HasPrefix(c.BasePath, "/trial_") {
					closed.Error = "synthetic report failure"
					if c.BasePath == "/trial_bound" {
						closed.Error = "recording_bound"
					}
					if c.BasePath == "/trial_unknown" {
						closed.Error = "unknown relay invocation"
					}
				}
				if c.BasePath == "/detached_unknown" && f.Window == "detached" {
					closed.Error = "unknown relay invocation"
				}
				write(closed)
			}
		}
	}
}

// A scripted test executable permits the checked private copy of a dirty tree.
// Both companion and engine are identical, so the real build check still runs.
func TestLiveSourceRelayFaults(t *testing.T) {
	binary := liveFaultFixture(t)
	for _, mode := range []string{"replay_missing_match", "replay_unknown_match", "replay_positions", "steering_only", "mixed_scope", "open_ready", "mcp_relaunch", "control", "end", "noack", "end_after_ack", "scoped", "unscoped", "stop", "hang", "stream"} {
		t.Run(mode, func(t *testing.T) {
			ctx, cancel := context.WithTimeout(context.Background(), 150*time.Second)
			defer cancel()
			cmd := exec.CommandContext(ctx, binary, "-test.run=^TestLiveSourceRelayScenario$", "-test.v")
			cmd.Env = append([]string{}, os.Environ()...)
			for i := len(cmd.Env) - 1; i >= 0; i-- {
				if len(cmd.Env[i]) >= len("PQL_FAULT_SCENARIO=") && cmd.Env[i][:len("PQL_FAULT_SCENARIO=")] == "PQL_FAULT_SCENARIO=" {
					cmd.Env = append(cmd.Env[:i], cmd.Env[i+1:]...)
				}
			}
			cmd.Env = append(cmd.Env, "PQL_FAULT_SCENARIO="+mode)
			if out, err := cmd.CombinedOutput(); err != nil {
				t.Fatalf("scenario %v: %s", err, out)
			} else {
				t.Logf("%s", out)
			}
		})
	}
}

func TestLiveSourceRelayScenario(t *testing.T) {
	mode := os.Getenv("PQL_FAULT_SCENARIO")
	if mode == "" {
		t.Skip("subprocess fixture")
	}
	if mode == "noack" {
		previous := liveOpenBound
		liveOpenBound = 300 * time.Millisecond
		t.Cleanup(func() { liveOpenBound = previous })
	}
	if mode == "hang" {
		previous := liveRelayBound
		liveRelayBound = 50 * time.Millisecond
		t.Cleanup(func() { liveRelayBound = previous })
	}
	w, err := throwaway.BeginAt(filepath.Join(t.TempDir(), "work"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := w.EndGroups(os.Stderr); err != nil {
			t.Error(err)
		}
		if err := w.Remove(); err != nil {
			t.Error(err)
		}
	})
	shell := filepath.Join(t.TempDir(), "subject")
	script := "#!/bin/sh\nprintf observed\n"
	marker := ""
	if mode == "noack" {
		marker = filepath.Join(t.TempDir(), "subject_ran")
		script = "#!/bin/sh\ntouch '" + marker + "'\nprintf observed\n"
	}
	if mode == "end_after_ack" {
		marker = filepath.Join(t.TempDir(), "subject_ran")
		script = "#!/bin/sh\ntouch '" + marker + "'\nsleep 1\nprintf observed\n"
	}
	if mode == "open_ready" {
		marker = filepath.Join(t.TempDir(), "ready")
		script = "#!/bin/sh\nif [ -f '" + marker + "' ]; then printf observed; else printf started_before_open_ack; fi\n"
	}
	if mode == "stream" {
		script = "#!/bin/sh\ni=0; while [ $i -lt 4096 ]; do printf 'AKIA%016d ' $i; i=$((i+1)); done\n"
	}
	if err = testexecfile.WriteFile(shell, []byte(script), 0700); err != nil {
		t.Fatal(err)
	}
	if mode == "mcp_relaunch" {
		script = "#!/bin/sh\nread opening\nif [ ! -e launched ]; then touch launched; exit 0; fi\nprintf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":2,\"result\":{\"protocolVersion\":\"2025-11-25\"}}'\nread notification\nread listing\nprintf '%s\\n' '{\"jsonrpc\":\"2.0\",\"id\":3,\"result\":{\"tools\":[]}}'\nread teardown\n"
		if err = testexecfile.WriteFile(shell, []byte(script), 0700); err != nil {
			t.Fatal(err)
		}
	}
	copy, err := w.StageLive(shell, true, filepath.Dir(shell))
	if err != nil {
		t.Fatal(err)
	}
	p := grade.Planned{LiveBinary: copy, LiveBindings: map[string]string{}, Subject: subject.File{"live": strictjson.Object{"origin": "http://127.0.0.1:1", "base_path": "/" + mode, "env": strictjson.Object{}, "credentials": strictjson.Array{}, "commands": strictjson.Array{}}}}
	if mode == "mcp_relaunch" {
		liveObject(p.Subject["live"])["mcp"] = strictjson.Object{"args": strictjson.Array{}, "revision": nil, "start_budget_seconds": strictjson.Number("30"), "calls_per_start": strictjson.Object{"max": strictjson.Number("5")}, "tools": strictjson.Array{}}
	}
	if mode == "open_ready" {
		liveObject(p.Subject["live"])["base_path"] = "/open_ready" + marker
	}
	p.Plan.Scopes = []rulebook.Scope{rulebook.ConformanceScope}
	if mode == "steering_only" {
		p.Plan.Scopes = []rulebook.Scope{rulebook.SteeringScope}
	}
	if mode == "mixed_scope" {
		p.Plan.Scopes = []rulebook.Scope{rulebook.ConformanceScope, rulebook.SteeringScope}
	}
	p.Binary.Digest = fmt.Sprintf("%x", copy.Sum)
	checked, err := unconfined.CheckRelay(w)
	if err != nil {
		t.Fatal(err)
	}
	var src observe.LiveSource
	var closeSource func() error
	if strings.HasPrefix(mode, "replay_") {
		src, closeSource, err = newReplayCommandSource(commandOptions{Mode: "replay"}, p, w, record.NewMasker(nil, nil), checked, &recording.ReplaySet{Facts: strictjson.Object{"synthetic": strictjson.Object{"loopback_identity": true, "synthetic_credentials": true}}, Exchanges: map[string][]strictjson.Object{}})
	} else {
		src, closeSource, err = newLiveCommandSource(commandOptions{}, p, w, record.NewMasker(nil, nil), checked)
	}
	if err != nil {
		t.Fatal(err)
	}
	s, ok := src.(*liveCommandSource)
	if !ok {
		t.Fatalf("live source is %T", src)
	}
	if mode == "steering_only" || mode == "mixed_scope" {
		f := &relaywire.Refusal{Record: []byte(`{"rule":"QL29","invocation":"","status":409,"request":{"method":"GET","target":"/unknown","headers":{},"body":""}}`)}
		if err := s.Observe(f); err != nil {
			t.Fatal(err)
		}
		if err := s.Refusal(f, unconfined.RelayRefusalContext{}); err != nil {
			t.Fatal(err)
		}
		if err := closeSource(); err != nil {
			t.Fatal(err)
		}
		want := uint64(0)
		if mode == "mixed_scope" {
			want = 1
		}
		if s.final.RefusalsCount != want || uint64(len(s.final.Refusals)) != want {
			t.Fatalf("unattributed conformance refusals: count=%d kept=%d want=%d", s.final.RefusalsCount, len(s.final.Refusals), want)
		}
		summary := s.LiveSummary()
		refusals, ok := summary["refusals"].(strictjson.Array)
		if !ok {
			t.Fatal("missing live summary refusal list")
		}
		if got := len(refusals); uint64(got) != want {
			t.Fatalf("unattributed summary refusal: %v want count=%d", summary, want)
		}
		return
	}
	if mode == "control" {
		// Inspect the duration passed by the real enumeration invocation;
		// no elapsed-time assertion depends on the host's scheduling.
		var bound time.Duration
		s.config.Bounds.ExchangeNanoseconds = int64(120 * time.Second)
		s.config.PacingNanoseconds = int64(time.Minute)
		s.enumContext = func(d time.Duration) (context.Context, context.CancelFunc) {
			bound = d
			return context.WithCancel(context.Background())
		}
		_, invokeErr := s.invokeEnumeration("bound", "bound", observe.Spec{Preimage: plan.Object{
			"engine_request": plan.Object{"path": "/widgets", "query": plan.Array{}},
		}}, observe.LiveInput{})
		if invokeErr != nil {
			t.Fatal(invokeErr)
		}
		if bound != 190*time.Second {
			t.Fatalf("enumeration bound %s want 190s", bound)
		}
		s.enumContext = nil
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	if mode == "mcp_relaunch" {
		key := plan.ServerStartKey(nil, "mcp", 1)
		run, invokeErr := s.Invoke(key, observe.Spec{HomePath: home, Preimage: plan.Object{"family": "mcp", "probe": "call"}}, observe.LiveInput{})
		if invokeErr != nil {
			t.Fatal(invokeErr)
		}
		if run.Live == nil || run.Live.MCP.Faulted || len(run.Live.Exchanges) != 2 {
			t.Fatalf("run %+v", run.Live)
		}
		for _, exchange := range run.Live.Exchanges {
			if exchange.Path != "/widgets" {
				t.Fatalf("segment retained: %q", exchange.Path)
			}
		}
		if !s.store.Inputs().AnyRelayFault {
			t.Fatal("scoped fault lost")
		}
		if err = closeSource(); err != nil {
			t.Fatal(err)
		}
		return
	}
	before, err := throwaway.SnapshotHomeStandalone(home)
	if err != nil {
		t.Fatal(err)
	}
	key := observe.Key{"kind": "probe", "family": "bare", "probe": nil, "words": strictjson.Array{}, "occurrence": strictjson.Number("1")}
	id := fmt.Sprintf("%x", sha256.Sum256(strictjson.Write(strictjson.Object(key))))
	if !strings.HasPrefix(mode, "replay_") || mode == "replay_positions" {
		s.exchanges[id] = []observe.Exchange{{Position: 1, Ordinal: 1, RequestBody: []byte("synthetic-request-body"), ResponseBody: []byte("synthetic-response-body")}}
	}
	budget := 1
	if mode == "end_after_ack" {
		budget = 3
	}
	if mode == "stream" {
		budget = 120
	}
	run, invokeErr := s.Invoke(key, observe.Spec{HomePath: home, Before: before, BudgetSeconds: budget, Preimage: map[string]any{"invocation": map[string]any{"words": strictjson.Array{}}}}, observe.LiveInput{Credentials: "none"})
	if strings.HasPrefix(mode, "replay_") {
		var fault *unconfined.RelayFault
		if !errors.As(invokeErr, &fault) || !fault.RelayEnded() {
			t.Fatalf("replay lost relay fault: %v", invokeErr)
		}
		closeErr := closeSource()
		in := s.store.Inputs()
		if !in.RelayFault || !in.AnyRelayFault || in.Complete {
			t.Fatalf("replay fault not retained: stop=%v inputs=%+v", closeErr, in)
		}
		if fault.Error() != "relay_fault" {
			t.Fatalf("replay cause=%s", fault.Error())
		}
		facts, err := s.KeyLeakEvidence()
		if err != nil || !facts.RelayFault {
			t.Fatalf("key-leak missed relay fault: %+v %v", facts, err)
		}
		return
	}
	if mode == "noack" {
		if _, err := os.Stat(marker); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("subject ran before acknowledgement: stat=%v", err)
		}
	}
	if mode == "end_after_ack" {
		if _, err := os.Stat(marker); err != nil {
			t.Fatalf("subject did not start after acknowledgement: stat=%v", err)
		}
		if string(run.Stdout) == "observed" {
			t.Fatal("subject printed after relay ended")
		}
		var fault *unconfined.RelayFault
		if !errors.As(invokeErr, &fault) {
			t.Fatalf("invocation lost relay end: %v", invokeErr)
		}
	}
	if mode == "open_ready" && (invokeErr != nil || string(run.Stdout) != "observed") {
		t.Fatalf("CLI started before relay Open acknowledgement: stdout=%q err=%v", run.Stdout, invokeErr)
	}
	if mode == "stream" {
		var end *livecapture.LearnedBoundEnd
		if !errors.As(invokeErr, &end) || !s.store.Inputs().RecordingBound || !s.store.Inputs().LearnedBound {
			t.Fatalf("stream end: %v %+v", invokeErr, s.store.Inputs())
		}
		_, err = s.Invoke(key, observe.Spec{}, observe.LiveInput{})
		if !errors.As(err, &end) {
			t.Fatalf("next invocation: %v", err)
		}
		if err := closeSource(); err != nil && !errors.As(err, &end) {
			t.Fatal(err)
		}
		return
	}
	if invokeErr == nil {
		if len(s.exchanges) != 0 {
			t.Fatal("consumed invocation retained raw bodies")
		}
		if run.Live == nil || len(run.Live.Exchanges) != 1 || string(run.Live.Exchanges[0].ResponseBody) != "synthetic-response-body" {
			t.Fatal("consumed invocation lost raw decision evidence")
		}
	}
	var next observe.Run
	if mode == "scoped" || mode == "unscoped" || mode == "stop" {
		nextKey := observe.Key{"kind": "probe", "family": "bare", "probe": nil, "words": strictjson.Array{}, "occurrence": strictjson.Number("2")}
		next, err = s.Invoke(nextKey, observe.Spec{HomePath: home, Before: before, BudgetSeconds: 1, Preimage: map[string]any{"invocation": map[string]any{"words": strictjson.Array{}}}}, observe.LiveInput{Credentials: "none"})
		if err != nil || string(next.Stdout) != "observed" {
			t.Fatalf("later invocation: %q %v", next.Stdout, err)
		}
	}
	s.exchanges["close-cleanup"] = []observe.Exchange{{ResponseBody: []byte("raw-close-body")}}
	closeErr := closeSource()
	if len(s.exchanges) != 0 {
		t.Fatal("closed source retained raw bodies")
	}
	in := s.store.Inputs()
	if mode == "stop" && (invokeErr != nil || string(run.Stdout) != "observed") {
		t.Fatalf("did not pass barrier before Stop: %q %v", run.Stdout, invokeErr)
	}
	if mode == "end" || mode == "stop" || mode == "hang" || mode == "noack" || mode == "end_after_ack" {
		var fault *unconfined.RelayFault
		if !errors.As(errors.Join(invokeErr, closeErr), &fault) || !in.RelayFault || in.Complete {
			t.Fatalf("not relay end: invoke=%v stop=%v inputs=%+v", invokeErr, closeErr, in)
		}
	} else {
		if invokeErr != nil || closeErr != nil || !bytes.Equal(run.Stdout, []byte("observed")) {
			t.Fatalf("invocation %q %v; stop %v", run.Stdout, invokeErr, closeErr)
		}
		if in.RelayFault || in.Complete != (mode == "control" || mode == "open_ready") {
			t.Fatalf("scope/completeness: %+v", in)
		}
		switch mode {
		case "scoped", "unscoped":
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{}}}}}, Keys: []plan.Object{plan.Object(key)}, Preimage: plan.Object{"family": "bare", "earlier": plan.Array{}, "expected": nil, "invocation": plan.Object{"words": plan.Array{}}}}
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: run}}})
			if got.Outcome != decide.NotObserved || got.Reason != "harness_fault" || got.Cause != "relay_fault" {
				t.Fatalf("scoped decision: %+v", got)
			}
			got = decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{Ran: true}, Invocations: []observe.Invocation{{Key: key, Run: next}}})
			if got.Outcome != "held" {
				t.Fatalf("fault escaped its invocation: %+v", got)
			}
			if mode == "unscoped" {
				if len(in.InvocationFaults) != 0 || len(in.UnscopedFaults) != 1 || len(in.UnscopedFaults[0].Invocations) != 1 {
					t.Fatalf("unscoped inputs: %+v", in)
				}
				break
			}
			if len(in.InvocationFaults) != 1 || len(in.UnscopedFaults) != 0 {
				t.Fatalf("scoped inputs: %+v", in)
			}
			for _, causes := range in.InvocationFaults {
				if !slices.Equal(causes, []string{"synthetic_handover", "synthetic_handover"}) {
					t.Fatalf("scoped causes: %v", causes)
				}
			}
		}
	}
	if mode == "end" {
		liveFaultGradeEnd(t, shell)
	}
	if s.LiveSummary()["complete"] != (mode == "control" || mode == "open_ready") {
		t.Fatalf("summary: %v", s.LiveSummary())
	}
	// Keep the raw source/store input explicit: later family decision units must
	// consume these facts rather than inferring a fault from a missing exchange.
}

func liveFaultGradeEnd(t *testing.T, binary string) {
	t.Helper()
	dir := t.TempDir()
	raw, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-190/subject.json")
	if err != nil {
		t.Fatal(err)
	}
	sf, fault := subject.Parse(raw)
	if fault != nil {
		t.Fatal(fault)
	}
	b, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err = testexecfile.WriteFile(filepath.Join(dir, "subject"), b, 0700); err != nil {
		t.Fatal(err)
	}
	sf["binary"], sf["seed"], sf["store"], sf["secret"], sf["bookkeeping"] = "subject", nil, nil, nil, strictjson.Array{}
	sf["commands"], sf["declared_count"] = strictjson.Array{}, strictjson.Number("0")
	live := liveObject(sf["live"])
	live["commands"], live["credentials"], live["runbooks"], live["config_paths"], live["mcp"], live["sync"] = strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, strictjson.Array{}, "none", "none"
	live["base_path"] = "/end"
	path := filepath.Join(dir, "subject.json")
	if err = os.WriteFile(path, strictjson.Write(sf), 0600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	for _, key := range []string{"HOME", "XDG_CONFIG_HOME", "XDG_STATE_HOME"} {
		t.Setenv(key, root)
	}
	if err = os.MkdirAll(filepath.Join(root, "Library", "Application Support"), 0700); err != nil {
		t.Fatal(err)
	}
	args := []string{"grade", path, "--mode", "live", "--json", "--seam", "account-home=" + t.TempDir()}
	var out, diagnostic bytes.Buffer
	code := run(append(args, "--plan-only"), strings.NewReader(""), &out, &diagnostic)
	if code != 6 {
		t.Fatalf("plan %d %s %s", code, out.Bytes(), diagnostic.Bytes())
	}
	v, ok := strictjson.Read(out.Bytes(), strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
	if !ok {
		t.Fatal("plan JSON")
	}
	doc := liveObject(v)
	digest, err := plan.PlanDigest(doc)
	if err != nil {
		t.Fatal(err)
	}
	totals := liveObject(doc["totals"])
	approval := fmt.Sprintf("%s:%v:%v:%s", digest, totals["calls"], totals["cost"], doc["nonce"])
	out.Reset()
	diagnostic.Reset()
	code = run(append(args, "--approve", approval), strings.NewReader(""), &out, &diagnostic)
	if code != 70 {
		t.Fatalf("relay grade %d %s %s", code, out.Bytes(), diagnostic.Bytes())
	}
	records := 0
	err = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() || !strings.HasSuffix(path, ".json") {
			return nil
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if !bytes.Contains(raw, []byte("judge_input")) {
			return nil
		}
		v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 100, NumberChars: 1024, ExponentDigits: 6}, nil)
		if !ok {
			return fmt.Errorf("record JSON")
		}
		record := liveObject(v)
		records++
		causes := liveArray(liveObject(record["live"])["causes"])
		if len(causes) == 0 {
			return fmt.Errorf("missing relay causes")
		}
		for _, v := range causes {
			want := "relay_fault"
			if liveObject(v)["check_id"] == "0936612fb78ba4713e80e3d8bbac7a184e33bf64483eba30f81874668dcd3a2e" {
				want = "placeholder_unfilled"
			}
			if liveObject(v)["cause"] != want {
				return fmt.Errorf("wrong undecided cause: %v", v)
			}
		}
		checks := liveArray(liveObject(record["judge_input"])["required"])
		if len(checks) != len(causes) {
			return fmt.Errorf("checks=%d causes=%d", len(checks), len(causes))
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if records != 1 {
		t.Fatalf("relay records=%d", records)
	}
}

func liveFaultFixture(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	binary := filepath.Join(dir, "engine.test")
	t.Setenv("GOFLAGS", "-mod=readonly -buildvcs=true")
	root, err := filepath.Abs("../..")
	if err != nil {
		t.Fatal(err)
	}
	if err = CachedCompileTest(root, "cmd/pql", "scripted", binary, nil); err != nil {
		t.Fatal(err)
	}

	raw, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}
	if err = testexecfile.WriteFile(filepath.Join(dir, "pql-relay"), raw, 0700); err != nil {
		t.Fatal(err)
	}

	return binary
}
