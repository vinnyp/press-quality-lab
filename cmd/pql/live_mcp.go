package main

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

type liveMCPSession struct {
	client            *mcp.Client
	segment, id, base string
	window            string
	run               observe.Run
	lastFacts         *observe.LiveFacts
	remainders        int
	homeScan          func()
	homeScanned       bool
}

func mcpID(key observe.Key) string {
	sum := sha256.Sum256(strictjson.Write(strictjson.Object(key)))
	return hex.EncodeToString(sum[:])
}

func mcpObserved(a mcp.Answer) observe.Run {
	if a.CopyChanged {
		return observe.Run{CopyChanged: true}
	}
	t := a.Timing
	r := observe.Run{Stdout: a.Stdout, StdoutSeen: int64(len(a.Stdout)), StdoutCut: a.StdoutCut, Live: &observe.LiveFacts{
		CouldNotStart: a.CouldNotStart,
		Timing:        observe.LiveTiming{Budget: t.Budget, Elapsed: t.Elapsed, Deadline: t.Deadline, Ceiling: t.Ceiling, OverBudget: t.OverBudget, AtCeiling: t.AtCeiling, CallsExceeded: t.CallsExceeded, RemoteFailed: t.RemoteFailed, KnownFastWithin: t.KnownFastWithin, Extended: t.Extended},
		MCP:           &observe.MCPFacts{Result: append([]byte(nil), a.Result...), Kind: a.Kind, ErrorMessage: a.ErrorMessage, InputRequired: a.InputRequired, Faulted: a.Faulted, Cut: a.Cut, Crashed: a.Crashed, ServerEnded: a.ServerEnded}}}
	r.Live.LeakTexts = []observe.LeakText{{Place: "mcp_raw", Bytes: append([]byte(nil), a.Stdout...), Cut: a.StdoutCut}}
	for _, result := range a.Results {
		r.Live.LeakTexts = append(r.Live.LeakTexts, observe.LeakText{Place: "mcp_result", Bytes: append([]byte(nil), result.Bytes...), Cut: result.Cut})
	}
	if len(a.Results) == 0 && a.Result != nil {
		r.Live.LeakTexts = append(r.Live.LeakTexts, observe.LeakText{Place: "mcp_result", Bytes: append([]byte(nil), a.Result...), Cut: a.Cut})
	}
	// A later invocation still carries its own declared budget, set by the caller.
	if a.Timeout {
		r.End.EngineKilled = true
		r.End.BudgetExpired = true
		r.End.RunningAtBudget = true
	}
	v, ok := strictjson.Read(a.Result, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
	if ok {
		obj := liveObject(v)
		if structured, present := obj["structuredContent"]; present {
			content, err := jcs.Canonical(structured)
			if err == nil {
				r.Live.MCP.Content = content
			} else {
				// Strict parsing above validated the message. RawMessage keeps
				// the member's original bytes when RFC 8785 has no form.
				var members map[string]json.RawMessage
				if err := json.Unmarshal(a.Result, &members); err != nil {
					panic(err)
				}
				r.Live.MCP.Content = append([]byte(nil), members["structuredContent"]...)
			}
		} else {
			for _, item := range liveArray(obj["content"]) {
				o := liveObject(item)
				if o["type"] == "text" {
					r.Live.MCP.Content = append(r.Live.MCP.Content, []byte(liveString(o["text"]))...)
				}
			}
		}
	}
	if a.Kind == "rpc_error" {
		r.Live.MCP.Content = []byte(a.ErrorMessage)
	}
	return r
}

func (s *liveCommandSource) mcpBudget(id string, seconds, maximum int) mcp.Budget {
	var origin time.Time
	var previous time.Duration
	return func(elapsed time.Duration) (mcp.Timing, error) {
		if origin.IsZero() || elapsed == 0 || elapsed < previous {
			origin = time.Now().Add(-elapsed)
		}
		previous = elapsed
		facts, err := s.relay.BudgetIntervals(id, origin).Snapshot()
		if err != nil {
			return mcp.Timing{}, err
		}
		t, err := (unconfined.Budget{Duration: time.Duration(seconds) * time.Second, MaxCalls: maximum, Pacing: time.Duration(s.config.PacingNanoseconds)}).Measure(elapsed, facts, s.process.KnownFastWithin)
		return mcp.Timing(t), err
	}
}

func (s *liveCommandSource) openMCPWindow(key observe.Key, spec observe.Spec, in observe.LiveInput, id, segment, server string, tool bool) error {
	if s.keyLeaks != nil {
		s.keyLeaks.subject(id)
	}
	raw := strictjson.Write(strictjson.Object(key))
	context := unconfined.RelayRefusalContext{Key: raw, TargetPrefix: "/" + s.config.Prefix + "/" + segment}
	if s.replay != nil {
		if err := s.replay.Open(id, s.replayInvocationPolicy(key, spec.Preimage)); err != nil {
			return err
		}
	}
	if s.placeCredentials != nil {
		s.placeCredentials(id, livePlaced(s.config, key, spec, in))
	}
	if err := s.store.OpenInvocation(id, context); err != nil {
		return err
	}
	return s.openReady(relaywire.Open{Invocation: id, Segment: segment, Server: server, Tool: tool, Given: in.Credentials == "supplied", NotNeeded: !spec.NeedsCredential}, context)
}

func (s *liveCommandSource) endMCPWindow(key observe.Key, spec observe.Spec, id, segment, base string, r observe.Run) (observe.Run, error) {
	ctx, cancel := contextWithRelayBound()
	defer cancel()
	err := s.relay.Close(ctx, relaywire.Close{Invocation: id, Segment: segment, Window: s.mcpWindow(id)})
	if s.replay != nil {
		s.replay.Close(id)
	}
	var scoped *unconfined.RelayInvocationFault
	if errors.As(err, &scoped) {
		err = nil
	}
	s.mu.Lock()
	xs := append([]observe.Exchange(nil), s.exchanges[id]...)
	delete(s.exchanges, id)
	server := id
	if key["kind"] == "tool_call" {
		server = mcpID(liveObject(key["start"]))
	}
	if r.Live != nil {
		r.Live.Unattributed = s.mcpUnattributed[id] || s.mcpUnattributed[server]
	}
	s.mu.Unlock()
	for i := range xs {
		xs[i].Path = s.store.InvocationPath(id, xs[i].Path)
	}
	decide.PositionLiveExchanges(plan.Check{Mode: plan.LiveMode, Subject: plan.Object(s.p.Subject), Preimage: spec.Preimage}, xs)
	if r.Live != nil {
		r.Live.Exchanges = xs
		s.requestPolicy(r.Live)
		r.Live.BaseURL = base
		s.applyRelayInputs(r.Live, id)
	}
	if r.Live != nil {
		for _, text := range r.Live.LeakTexts {
			s.store.LearnText(string(text.Bytes))
		}
	}
	s.store.LearnText(string(r.Stdout))
	s.store.LearnText(string(r.Stderr))
	if r.Live != nil && r.Live.MCP != nil {
		s.store.LearnText(string(r.Live.MCP.Content))
		s.store.LearnText(r.Live.MCP.ErrorMessage)
	}
	return r, s.invocationEnd(nil, err)
}

func (s *liveCommandSource) startMCP(key observe.Key, spec observe.Spec, in observe.LiveInput) (*liveMCPSession, error) {
	if s.mcpSessions == nil {
		s.mcpSessions = map[string]*liveMCPSession{}
	}
	id := mcpID(key)
	if session := s.mcpSessions[id]; session != nil {
		return session, nil
	}
	seg, err := liveToken()
	if err != nil {
		return nil, err
	}
	seg = seg[:16]
	session := &liveMCPSession{id: id, segment: seg, base: fmt.Sprintf("http://127.0.0.1:%d/%s/%s", s.relay.Port(), s.config.Prefix, seg)}
	s.mcpSessions[id] = session
	m := liveObject(liveObject(s.p.Subject["live"])["mcp"])
	seconds := liveNumber(m["start_budget_seconds"])
	spec.NeedsCredential = plan.MCPStartNeedsCredential(plan.Object(s.p.Subject), key)
	if spec.NeedsCredential {
		in.Credentials = "supplied"
	} else {
		in.Credentials = "none"
	}
	changed, err := s.mcpCopy.Changed()
	if err != nil || changed {
		session.run = observe.Run{CopyChanged: true}
		return session, nil
	}
	if err = s.openMCPWindow(key, spec, in, id, seg, id, false); err != nil {
		return nil, err
	}
	l := liveObject(s.p.Subject["live"])
	declared := map[string]string{}
	for name, value := range liveObject(l["env"]) {
		declared[name] = liveString(value)
	}
	if spec.Preimage["probe"] == "forced_budget" && liveNumber(key["occurrence"]) == plan.MCPBudgetedStartOccurrence {
		output := liveObject(m["output_budget"])
		if name := liveString(liveObject(output["setting"])["env"]); name != "" {
			small := 1024
			if output["unit"] == "items" {
				small = 2
			}
			declared[name] = fmt.Sprint(small)
		}
	}
	settings := unconfined.Settings{Home: spec.HomePath, AccountHome: s.accountHome, Declared: declared, Credentials: liveCredentialValues(s.config, in), NeedsCredential: spec.NeedsCredential, BaseName: liveString(liveObject(l["base_url"])["env"]), BaseURL: session.base, StoreName: liveString(l["store_env"])}
	if name := liveString(s.p.Subject["store"]); name != "" {
		settings.StorePath = filepath.Join(spec.HomePath, name)
	}
	env, err := unconfined.Environment(settings)
	if err != nil {
		return nil, err
	}
	c, a, err := mcp.Start(mcp.Options{Workspace: s.process.Workspace, Directory: spec.HomePath, Copy: s.mcpCopy, Args: liveStrings(liveArray(m["args"])), Launcher: unconfined.Launcher{}, Environment: env, Revision: liveString(m["revision"]), Relaunch: func() ([]string, error) {
		ctx, cancel := contextWithRelayBound()
		defer cancel()
		var scoped *unconfined.RelayInvocationFault
		if err := s.relay.Close(ctx, relaywire.Close{Invocation: id, Segment: session.segment, Window: session.window}); err != nil && !errors.As(err, &scoped) {
			return nil, err
		}
		seg, err := liveToken()
		if err != nil {
			return nil, err
		}
		session.segment = seg[:16]
		session.window = "relaunch"
		session.base = fmt.Sprintf("http://127.0.0.1:%d/%s/%s", s.relay.Port(), s.config.Prefix, session.segment)
		settings.BaseURL = session.base
		raw := strictjson.Write(strictjson.Object(key))
		context := unconfined.RelayRefusalContext{Key: raw, TargetPrefix: "/" + s.config.Prefix + "/" + session.segment}
		if err := s.store.OpenInvocation(id, context); err != nil {
			return nil, err
		}
		if err := s.openReady(relaywire.Open{Invocation: id, Segment: session.segment, Window: session.window, Server: id, Given: in.Credentials == "supplied", NotNeeded: !spec.NeedsCredential}, context); err != nil {
			return nil, err
		}
		return unconfined.Environment(settings)
	}, Budget: s.mcpBudget(id, seconds, liveNumber(liveObject(m["calls_per_start"])["max"]))})
	session.client = c
	if err != nil {
		return nil, err
	}
	if a.CopyChanged || a.CouldNotStart {
		run := mcpObserved(a)
		if run.Live != nil {
			run.Live.Timing.Budget = time.Duration(seconds) * time.Second
		}
		session.run, err = s.endMCPWindow(key, spec, id, session.segment, session.base, run)
		session.lastFacts = run.Live
		return session, err
	}
	start := mcpObserved(a).Live.MCP
	var tools []json.RawMessage
	if a.Kind == "result" && !a.Faulted && !a.Cut {
		tools, a, err = c.List()
	} else {
		if c != nil {
			err = c.Close()
		}
		a = mcp.Answer{ServerEnded: true, Timing: a.Timing, Stdout: a.Stdout, StdoutCut: a.StdoutCut, Results: a.Results}
	}
	if err != nil {
		return nil, err
	}
	run := mcpObserved(a)
	start.InputRequired = start.InputRequired || a.InputRequired
	run.Live.MCP.Start = start

	if run.Live.Timing.Budget == 0 {
		run.Live.Timing.Budget = time.Duration(seconds) * time.Second
	}
	observeMCPListing(&run, tools, a.Results)
	session.lastFacts = run.Live
	if c != nil {
		session.remainders = len(c.StdoutRemainder)
	}
	session.run, err = s.endMCPWindow(key, spec, id, session.segment, session.base, run)
	return session, err
}

func (s *liveCommandSource) invokeMCP(key observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	start := key
	if key["kind"] == "tool_call" {
		start = liveObject(key["start"])
	}
	session, err := s.startMCP(start, spec, in)
	if key["kind"] == "tool_call" && session != nil {
		err = errors.Join(err, s.positionReplayServed(start, session.run))
	}
	if err != nil {
		return observe.Run{}, err
	}
	if key["kind"] == "server_start" {
		return session.run, nil
	}
	if session.run.CopyChanged {
		return observe.Run{CopyChanged: true}, nil
	}
	if session.run.Live != nil && session.run.Live.CouldNotStart {
		run := session.run
		facts := *run.Live
		tool := plan.MCPTool(plan.Object(s.p.Subject), key["tool"])
		facts.Timing.Budget = time.Duration(mcpCallSeconds(key, spec, tool)) * time.Second
		run.Live = &facts
		return run, nil
	}
	if session.client == nil {
		return observe.Run{}, fmt.Errorf("MCP client missing")
	}
	id := mcpID(key)
	args := key["arguments"]
	if s.replay == nil {
		if value := s.mcpValues[liveString(key["tool"])]; value != "" {
			arguments := strictjson.Object{}
			for n, v := range liveObject(args) {
				arguments[n] = v
			}
			tool := plan.MCPTool(plan.Object(s.p.Subject), key["tool"])
			arguments[liveString(liveObject(tool["per_grade_arg"])["argument"])] = value
			args = arguments
		}
	}
	if s.replay != nil {
		_, args, err = replayArguments(key, spec.Preimage, strictjson.Object(s.p.Subject), s.replaySet, s.replayValues)
		if err != nil {
			return observe.Run{}, err
		}
	}
	if err = s.openMCPWindow(key, spec, in, id, session.segment, session.id, true); err != nil {
		return observe.Run{}, err
	}
	tool := plan.MCPTool(plan.Object(s.p.Subject), key["tool"])
	seconds := mcpCallSeconds(key, spec, tool)
	a, err := session.client.Call(liveString(key["tool"]), strictjson.Write(args), s.mcpBudget(id, seconds, liveNumber(liveObject(tool["calls"])["max"])), nil)
	if err != nil {
		return observe.Run{}, err
	}
	run := mcpObserved(a)
	if run.Live.Timing.Budget == 0 {
		run.Live.Timing.Budget = time.Duration(seconds) * time.Second
	}
	if liveObject(key["start"])["runbook"] != nil {
		authoredMCPStreams(&run)
	}
	session.lastFacts = run.Live
	session.remainders = len(session.client.StdoutRemainder)
	run, err = s.endMCPWindow(key, spec, id, session.segment, session.base, run)
	if spec.Preimage["probe"] == "forced_budget" {
		err = errors.Join(err, s.closeMCPSession(session))
		run.Stderr = append([]byte(nil), session.client.Stderr...)
		run.StderrSeen = int64(len(run.Stderr))
		run.StderrCut = session.client.StderrCut
		s.store.LearnText(string(run.Stderr))
		session.client = nil
	}
	return run, err
}

func (s *liveCommandSource) CloseMCP() error {
	var errs []error
	for _, session := range s.mcpSessions {
		if session.client != nil {
			errs = append(errs, s.closeMCPSession(session))
			session.client = nil
		}
		s.scanMCPHome(session)
	}
	return errors.Join(errs...)
}

func (s *liveCommandSource) scanMCPHome(session *liveMCPSession) {
	if !session.homeScanned && session.homeScan != nil {
		session.homeScanned = true
		session.homeScan()
	}
}

func (s *liveCommandSource) mcpWindow(id string) string {
	if session := s.mcpSessions[id]; session != nil {
		return session.window
	}
	return ""
}

// openReady orders any subject's first request after the relay has its segment
// and window. A pipe write alone does not order the subject's network request.
func (s *liveCommandSource) openReady(frame relaywire.Open, recording unconfined.RelayRefusalContext) error {
	ack := "open:" + frame.Invocation + ":" + frame.Window
	ready := make(chan struct{})
	s.mu.Lock()
	if s.mcpReady == nil {
		s.mcpReady = map[string]chan struct{}{}
	}
	s.mcpReady[ack] = ready
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		if s.mcpReady[ack] == ready {
			delete(s.mcpReady, ack)
		}
		s.mu.Unlock()
	}()
	frame.Acknowledge = ack
	if err := s.relay.Open(frame, recording); err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), liveOpenBound)
	defer cancel()
	select {
	case <-ready:
		return nil
	case <-s.relay.Faulted():
		return steeringOpenError(frame, ready, s.relay.Err())
	case <-ctx.Done():
		return s.relay.EndOnTimeout(ctx.Err())
	}
}

// closeMCPSession drains each start before the relay stops. Shutdown output is
// attached to the last invocation and scanned even if it was captured earlier.
func (s *liveCommandSource) closeMCPSession(session *liveMCPSession) error {
	c := session.client
	err := c.Close()
	var texts []observe.LeakText
	for _, stream := range c.StderrStarts {
		texts = append(texts, observe.LeakText{Place: "mcp_stderr", Bytes: append([]byte(nil), stream.Bytes...), Cut: stream.Cut})
	}
	for _, stream := range c.StdoutRemainder[session.remainders:] {
		texts = append(texts, observe.LeakText{Place: "mcp_raw", Bytes: append([]byte(nil), stream.Bytes...), Cut: stream.Cut})
	}
	session.remainders = len(c.StdoutRemainder)
	if session.lastFacts != nil {
		session.lastFacts.LeakTexts = append(session.lastFacts.LeakTexts, texts...)
	}
	for _, text := range texts {
		if s.keyLeaks != nil {
			s.keyLeaks.text(text.Place, text.Bytes, text.Cut, true)
		}
		s.store.LearnText(string(text.Bytes))
	}
	s.scanMCPHome(session)
	return err
}

func authoredMCPStreams(run *observe.Run) {
	m := run.Live.MCP
	run.Stdout = append([]byte(nil), m.Content...)
	if m.Kind == "rpc_error" {
		run.Stdout = nil
	}
	run.StdoutSeen = int64(len(run.Stdout))
	run.StdoutCut = m.Cut
	run.Stderr, run.StderrSeen, run.StderrCut = nil, 0, false
	if m.Kind == "error_result" || m.Kind == "rpc_error" {
		run.End.Code = 1
	}
}

func mcpCallSeconds(key observe.Key, spec observe.Spec, tool plan.Object) int {
	if liveObject(key["start"])["runbook"] != nil {
		return liveNumber(spec.Preimage["budget_seconds"])
	}
	return liveNumber(tool["budget_seconds"])
}

func observeMCPListing(run *observe.Run, tools []json.RawMessage, results []mcp.Stream) {
	for _, result := range results {
		value, valid := strictjson.Read(result.Bytes, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
		if _, page := liveObject(value)["tools"].(strictjson.Array); valid && page {
			run.Live.MCP.ListingObserved = true
		}
	}
	for _, raw := range tools {
		value, valid := strictjson.Read(raw, strictjson.Bounds{Bytes: 1 << 20, Depth: 512, NumberChars: 1 << 20, ExponentDigits: 1 << 20}, nil)
		name, named := liveObject(value)["name"].(string)
		if !valid {
			run.Live.MCP.Faulted = true
			continue
		}
		if !named {
			run.Live.MCP.NamelessEntry = true
			continue
		}
		run.Live.MCP.Names = append(run.Live.MCP.Names, name)
		run.Live.MCP.KeepToolHints(name, liveObject(value))
	}
}
