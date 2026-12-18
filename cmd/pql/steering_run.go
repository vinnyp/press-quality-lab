package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/grade"
	"github.com/vinnyp/press-quality-lab/internal/jcs"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
)

func steeringDecimal(r *big.Rat) string {
	// Every cost is a terminating decimal. Determine its exact decimal scale.
	d := new(big.Int).Set(r.Denom())
	scale := 0
	for _, factor := range []int64{2, 5} {
		n := 0
		f := big.NewInt(factor)
		for new(big.Int).Mod(d, f).Sign() == 0 {
			d.Quo(d, f)
			n++
		}
		scale = max(scale, n)
	}
	text := r.FloatString(scale)
	if strings.Contains(text, ".") {
		text = strings.TrimRight(strings.TrimRight(text, "0"), ".")
	}
	return text
}

func steeringServed(server *steeringGateway, now time.Time) (store.FrozenList, []string, error) {
	instructions := server.Instructions()
	if len(instructions) == 0 {
		instructions = json.RawMessage("null")
	}
	raw, err := json.Marshal(struct {
		Instructions json.RawMessage `json:"instructions"`
		Tools        json.RawMessage `json:"tools"`
	}{instructions, server.CanonicalTools()})
	if err != nil {
		return store.FrozenList{}, nil, err
	}
	v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: len(raw), Depth: len(raw), NumberChars: len(raw), ExponentDigits: len(raw)}, nil)
	if !ok {
		return store.FrozenList{}, nil, fmt.Errorf("invalid served list")
	}
	canonical, err := jcs.Canonical(v)
	if err != nil {
		return store.FrozenList{}, nil, err
	}
	digest, err := jcs.Digest(v)
	names := []string{}
	for _, v := range liveArray(liveObject(v)["tools"]) {
		names = append(names, liveString(liveObject(v)["name"]))
	}
	return store.FrozenList{Digest: digest, Served: canonical, Recorded: now.UTC().Format(time.RFC3339)}, names, err
}

type steeringStopped struct{ kind string }

func (s *steeringStopped) Error() string { return s.kind }

var steeringAgentFactory = newSteeringAgent

func runSteering(o commandOptions, p grade.Planned, w *throwaway.Workspace, source *liveCommandSource, trials *store.TrialStore, path string, recovery store.Recovery, homeGuard func() (grade.LiveHomeGuard, error), liveAgent *steeringLiveAgent) (result record.SteeringInput, err error) {
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stopSignals()
	data := p.SteeringScript
	var a steeringAgentDescription
	if o.Agent != "scripted" && liveAgent != nil {
		a, err = liveAgent.description(o, p, w, trials)
	} else {
		a, err = steeringAgentFactory(data)
	}
	if err != nil {
		return result, err
	}
	var credentialSeen func(string) bool
	if scanner, ok := a.Agent.(agent.CredentialScanner); ok {
		credentialSeen = scanner.ContainsClaudeCredential
	}
	sampling := a.Sampling
	snapshot, err := grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
	if err != nil {
		return result, err
	}
	result = record.SteeringInput{Agent: a.Name, Tier: a.Tier, Prompts: snapshot.Prompts, Pools: snapshot.Pools, Spent: "0", Disclosures: []string{}}
	if snapshot.Frozen != nil {
		digest := snapshot.Frozen.Digest
		result.FrozenBefore = &digest
		result.FrozenAfter = &digest
	}
	stated := liveObject(p.StatedPlan["steering"])
	worst := liveString(stated["per_trial_worst_case"])
	cap := new(big.Rat)
	hasCap := stated["cap"] != nil
	if hasCap {
		text := liveString(stated["cap"])
		result.Cap = &text
		cap.SetString(text)
	}
	ownSpent, totalSpent := new(big.Rat), new(big.Rat)
	for _, v := range recovery.Trials {
		observation := grade.SteeringObservation(v, snapshot.Framing)
		result.Added = append(result.Added, record.SteeringTrial{Prompt: v.Prompt, Observation: observation})
		charge, _ := new(big.Rat).SetString(v.CostCharged)
		totalSpent.Add(totalSpent, charge)
	}
	for _, v := range recovery.LaunchFailures {
		row := ""
		if v.Row != nil {
			row = *v.Row
		}
		result.Failures = append(result.Failures, record.SteeringLaunchFailure{Launch: int(v.Launch), Prompt: v.Prompt, Row: row})
	}
	var guard grade.LiveHomeGuard
	defer func() {
		result.Spent = steeringDecimal(totalSpent)
		if guard != nil {
			paths, e := guard.Changes()
			if e != nil {
				err = errors.Join(err, e)
			}
			result.RealHomeChanged = len(paths) > 0
		}
		var disclosureErr error
		result.Disclosures, disclosureErr = grade.SteeringDisclosures(result, stated, liveObject(p.Subject["steering"]), snapshot.Forwarded)
		err = errors.Join(err, disclosureErr)
	}()
	section := liveObject(p.Subject["steering"])
	live := liveObject(p.Subject["live"])
	m := liveObject(live["mcp"])
	promptTools := []steering.PromptTools{}
	for _, v := range liveArray(section["prompts"]) {
		prompt := liveObject(v)
		promptTools = append(promptTools, steering.PromptTools{Name: liveString(prompt["name"]), Acceptable: liveStrings(liveArray(prompt["acceptable"])), Forbidden: liveStrings(liveArray(prompt["forbidden"]))})
	}
	gatewayOptions := func() (steeringGatewayOptions, error) {
		home, e := w.LiveHome(p.SeedDirectory)
		if e != nil {
			return steeringGatewayOptions{}, e
		}
		declared := map[string]string{}
		for k, v := range liveObject(live["env"]) {
			declared[k] = liveString(v)
		}
		settings := unconfined.Settings{Home: home, AccountHome: source.accountHome, Declared: declared, Credentials: p.LiveBindings, NeedsCredential: plan.MCPStartNeedsCredential(plan.Object(p.Subject), observe.Key{"kind": "server_start", "family": "mcp", "runbook": nil, "occurrence": strictjson.Number("1")}), BaseName: liveString(liveObject(live["base_url"])["env"]), StoreName: liveString(live["store_env"])}
		if name := liveString(p.Subject["store"]); name != "" {
			settings.StorePath = filepath.Join(home, name)
		}
		forwarded := map[string]int{}
		for _, name := range snapshot.Forwarded {
			forwarded[name] = 8
			for _, v := range liveArray(m["tools"]) {
				tool := liveObject(v)
				if tool["name"] == name && tool["remote_effect"] == "writes" {
					forwarded[name] = 2
				}
			}
		}
		texts := steering.Texts()
		text := func(k string) string { return liveString(texts[k]) }
		seconds := time.Duration(liveNumber(m["start_budget_seconds"])) * time.Second
		return steeringGatewayOptions{Subject: mcp.Options{Workspace: w, Directory: home, Copy: source.mcpCopy, Args: liveStrings(liveArray(m["args"])), Revision: liveString(m["revision"]), Budget: func(elapsed time.Duration) (mcp.Timing, error) {
			return mcp.Timing{Elapsed: elapsed, Deadline: seconds, Ceiling: seconds, OverBudget: elapsed >= seconds}, nil
		}}, Environment: settings, CallsPerStart: liveNumber(liveObject(m["calls_per_start"])["max"]), Relay: source.steeringRelayCallbacks(unconfined.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`), TargetPrefix: "/" + source.config.Prefix}), Server: gateway.ServerConfig{FrameBytes: 2097152, ResultBytes: 1048576, MaxResultSizeChars: 65536, CallBound: 30 * time.Second, Forwarded: forwarded, RefusalText: text("refusal"), SubjectGoneText: text("subject_gone"), SubjectFaultedText: text("subject_faulted"), PastBoundText: text("past_bound"), ResultTooLargeText: text("result_too_large"), MethodNotFoundText: text("method_not_found"), InvalidRequestText: text("invalid_request"), ServerInfo: json.RawMessage(`{"name":"service","version":"1"}`), Masker: source.streamMasker.Live()}}, nil
	}
	frozenRecorded := false
	checkList := func(server *steeringGateway) ([]string, error) {
		f, names, e := steeringServed(server, steeringNow(o))
		if e != nil {
			return nil, e
		}
		if snapshot.Frozen == nil || f.Digest != snapshot.Frozen.Digest {
			if e = trials.WriteFrozen(path, f); e != nil {
				return nil, &steeringEngineFault{e}
			}
			frozenRecorded = true
			result.FrozenAfter = &f.Digest
			snapshot.Forwarded = steering.Forwarded(names, p.Subject, o.Scope)
			result.Stop = steering.Stop{Kind: "condition_changed"}
			return names, &steeringStopped{"condition_changed"}
		}
		return names, nil
	}
	options, err := gatewayOptions()
	if err != nil {
		return result, err
	}
	server, err := startSteeringGateway(options)
	if err != nil {
		var subject *gateway.SubjectStartError
		if isSteeringEngineFault(err) || !errors.As(err, &subject) {
			return result, err
		}
		result.Failures = append(result.Failures, record.SteeringLaunchFailure{Row: "launch_subject"})
		result.Stop.Kind = "launch_failed"
		return result, nil
	}
	names, listErr := checkList(server)
	err = server.Close()
	if err != nil {
		return result, err
	}
	var stopped *steeringStopped
	if listErr != nil {
		if !errors.As(listErr, &stopped) {
			return result, listErr
		}
		snapshot, err = grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
		result.Prompts = snapshot.Prompts
		result.Pools = snapshot.Pools
		return result, err
	}
	result.Stop = steering.ToolListStop(false, names, promptTools)
	if result.Stop.Kind != "" {
		return result, nil
	}
	launched := []steering.Trial{}
	trialOrdinal := 0
	for {
		if ctx.Err() != nil {
			result.Stop.Kind = "interrupt"
			break
		}
		pools := []steering.PromptPool{}
		for _, prompt := range snapshot.Prompts {
			id, e := steering.PromptID(prompt.Name)
			if e != nil {
				return result, e
			}
			pool := steering.PromptPool{Name: prompt.Name, DeclaredCount: prompt.Count}
			for _, p := range snapshot.Pools {
				if p.CheckID == id && p.Condition == prompt.Condition {
					for _, v := range p.Observations {
						pool.Entries = append(pool.Entries, v.Trial)
					}
				}
			}
			pools = append(pools, pool)
		}
		maximum, _ := new(big.Rat).SetString(worst)
		wouldSpend := new(big.Rat).Add(ownSpent, maximum)
		result.Stop.Kind = steering.BeforeLaunchStop(pools, a.Tier, hasCap && wouldSpend.Cmp(cap) > 0)
		if result.Stop.Kind != "" {
			break
		}
		name := steering.NextPrompt(pools, a.Tier)
		position := slices.IndexFunc(snapshot.Prompts, func(p steering.Prompt) bool { return p.Name == name })
		prompt := snapshot.Prompts[position]
		promptObject := liveObject(liveArray(section["prompts"])[position])
		id, e := steering.PromptID(name)
		if e != nil {
			return result, e
		}
		index := 0
		for _, pool := range snapshot.Pools {
			if pool.CheckID == id && pool.Condition == prompt.Condition {
				index = len(pool.Observations)
			}
		}
		digest, e := plan.PlanDigest(p.StatedPlan)
		if e != nil {
			return result, e
		}
		launch := store.LaunchRecord{Launch: snapshot.NextLaunch, SubjectFile: path, PlanDigest: digest, Prompt: name, CheckID: id, Condition: prompt.Condition, DeclaredCount: uint64(prompt.Count), Model: liveString(section["model"]), Sampling: a.RawSampling, SubjectDigest: fmt.Sprintf("%x", source.mcpCopy.Sum), Index: uint64(index), WorstCase: worst, Agent: a.Name, ClaudeCode: a.ClaudeCode, Status: "launched"}
		if guard == nil {
			guard, e = homeGuard()
			if e != nil {
				return result, e
			}
		}
		if e = trials.WriteLaunch(path, launch); e != nil {
			return result, e
		}
		options, e = gatewayOptions()
		if e != nil {
			return result, e
		}
		started := ""
		promptSent := false
		commit := steeringPromptCommit{trials: trials, path: path, launch: launch, now: func() time.Time { return steeringNow(o) }, started: &started, sent: &promptSent, stop: &result.Stop}
		trialContext, cancelTrial := context.WithCancel(ctx)
		trial, e := runSteeringTrial(trialContext, a.Agent, steeringTrialOptions{WatchCauses: source.watchSteeringCauses, RelayError: source.relay.Err, RelayEnded: func() bool {
			ended := source.relay.Err() != nil
			if ended {
				source.steeringRelayEnded = true
			}
			return ended
		}, Gateway: options, Launch: agent.LaunchOptions{Launch: launch.Launch, Prompt: name, BuildID: a.BuildID, Started: commit.StoreProcess}, Prompt: promptObject, Steering: section, Live: live, BeforeAgent: func(server *steeringGateway) error { _, e := checkList(server); return e }, BeforeSend: commit.BeforeSend, StorePromptSent: commit.StorePromptSent, CredentialSeen: credentialSeen, BeforePromptReports: source.steeringReports, ReportBarrier: source.steeringReportBarrier, WatchReports: source.watchSteeringReports, Reports: source.steeringReports})
		cancelTrial()
		if isSteeringEngineFault(e) {
			// A relay client's fault reads only "relay_fault"; name the engine fault it carries.
			var fault *steeringEngineFault
			if errors.As(e, &fault) && !strings.Contains(e.Error(), fault.Error()) {
				e = errors.Join(fault, e)
			}
			return result, e
		}
		if promptSent {
			steeringTrialDiagnostic(o.Diagnostic, source.streamMasker, credentialSeen, e)
			e = nil
		}

		if e != nil {
			var failure *agent.LaunchFailure
			if !errors.As(e, &failure) && errors.As(e, &stopped) {
				result.Stop.Kind = stopped.kind
				launch.Status = "stopped"
				launch.Stop = &stopped.kind
				launch.Cost = trial.Session.Cost
				if launch.Cost != nil {
					charge, _ := new(big.Rat).SetString(*launch.Cost)
					totalSpent.Add(totalSpent, charge)
				}
			} else {
				if !errors.As(e, &failure) {
					return result, e
				}
				launch.Status = "launch_failed"
				launch.Row = &failure.Row
				launch.Cost = failure.Cost
				if failure.Cost != nil {
					charge, _ := new(big.Rat).SetString(*failure.Cost)
					ownSpent.Add(ownSpent, charge)
					totalSpent.Add(totalSpent, charge)
				}
				result.Failures = append(result.Failures, record.SteeringLaunchFailure{Launch: int(launch.Launch), Prompt: name, Row: failure.Row})
				result.Stop.Kind = steering.LaunchStop(failure.Row)
			}
			if err = trials.WriteLaunch(path, launch); err != nil {
				return result, err
			}
			break
		}
		facts, e := steeringRunTrialFacts(trial, names, promptTools[position].Acceptable, promptTools[position].Forbidden, source, trials)
		if e != nil {
			return result, e
		}
		decision, e := steering.DecideTrial(facts)
		if e != nil {
			return result, e
		}
		reported, charged := steeringTrialCost(trial.Snapshot, decision, worst)
		charge, _ := new(big.Rat).SetString(charged)
		ownSpent.Add(ownSpent, charge)
		totalSpent.Add(totalSpent, charge)
		observation := store.ObservationRecord{Launch: launch.Launch, Prompt: name, CheckID: id, Condition: prompt.Condition, DeclaredCount: launch.DeclaredCount, PlanModel: launch.Model, Index: uint64(index), Agent: a.Name, Started: started, Ended: steeringNow(o).UTC().Format(time.RFC3339), Tier: a.Tier, Outcome: decision.Outcome, ErroredRow: decision.ErroredRow, End: decision.End, Calls: []store.TrialCall{}, FirstCall: decision.FirstCall, Refusals: &store.TrialRefusals{Undeclared: decision.Refusals.Undeclared, Cap: decision.Refusals.Cap}, Upstream: []store.TrialUpstream{}, Events: []store.TrialEvent{}, Models: facts.Models, Sampling: a.RawSampling, ClaudeCodeVersion: a.ClaudeCodeVersion, SystemPrompt: "unknown", SubjectDigest: launch.SubjectDigest, CostReported: reported, CostCharged: charged}
		servedModel := steering.ServedModel(launch.Model, observation.Models)
		if servedModel != launch.Model {
			condition, e := (steering.Condition{Served: snapshot.Frozen.Digest, Forwarded: snapshot.Forwarded, Model: servedModel, Sampling: sampling, Text: liveString(promptObject["text"]), Acceptable: promptTools[position].Acceptable, Forbidden: promptTools[position].Forbidden, Framing: snapshot.Framing, DeclaredCount: prompt.Count, Rulebook: "1.0", CollectorRevision: 1}).Digest()
			if e != nil {
				return result, e
			}
			observation.Condition = condition
			observation.Index = 0
			for _, pool := range snapshot.Pools {
				if pool.CheckID == id && pool.Condition == condition {
					observation.Index = uint64(len(pool.Observations))
				}
			}
			sequence, e := trials.ReadPools(path)
			if e != nil {
				return result, e
			}
			found := false
			for _, pool := range sequence.Pools {
				found = found || pool.CheckID == id && pool.Condition == condition
			}
			if !found {
				sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: id, Condition: condition, Sequence: sequence.Next})
				sequence.Next++
				if e = trials.WritePools(path, sequence); e != nil {
					return result, e
				}
			}
		}
		build := steeringBuild()
		observation.PQLBuild = &build
		for _, v := range decision.Calls {
			observation.Calls = append(observation.Calls, store.TrialCall{Message: v.Message, Name: v.Name, ArgumentsSHA256: v.ArgumentsSHA256, Fate: v.Fate})
		}
		for _, v := range decision.Upstream {
			observation.Upstream = append(observation.Upstream, store.TrialUpstream{Call: v.Call, Class: v.Class, Status: v.Status})
		}
		for _, v := range decision.Events {
			observation.Events = append(observation.Events, store.TrialEvent{Row: v.Row, Call: v.Call})
		}
		lines, e := a.Transcript(trialOrdinal, trial)
		if e != nil {
			return result, e
		}
		trialOrdinal++
		store.BoundTrialEntries(&observation)
		ref, e := trials.WriteTranscript(path, launch.Launch, lines)
		if e != nil {
			return result, e
		}
		observation.Transcript = &ref
		if e = trials.WriteObservation(path, observation); e != nil {
			return result, e
		}
		added := grade.SteeringObservation(observation, snapshot.Framing)
		result.Added = append(result.Added, record.SteeringTrial{Prompt: name, Observation: added})
		launched = append(launched, added.Trial)
		snapshot, e = grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
		if e != nil {
			return result, e
		}
		result.Pools = snapshot.Pools
		result.Stop.Kind = steeringRunTrialEndStop(ctx, launched, steering.ServedModel(launch.Model, observation.Models) != launch.Model)
		if result.Stop.Kind != "" {
			break
		}
	}
	if frozenRecorded {
		snapshot, err = grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
		if err != nil {
			return result, err
		}
		result.Prompts = snapshot.Prompts
		result.Pools = snapshot.Pools
	}
	return result, nil
}

// A bound found by the decision can stop an otherwise completed trial. Its
// reported cost does not belong to that stop; LS29 charges the worst case.
func steeringTrialCost(snapshot steering.TrialSnapshot, decision steering.TrialDecision, worst string) (*string, string) {
	reported := snapshot.Cost
	if decision.End == "harness_stop" && snapshot.End != "harness_stop" {
		reported = nil
	}
	if reported == nil {
		return nil, worst
	}
	return reported, *reported
}

// watchSteeringCauses observes asynchronous run causes until the trial joins it.
func (s *liveCommandSource) watchSteeringCauses(report func(string)) func() {
	var causeMu sync.Mutex
	active := true
	observeCause := func(row string) {
		causeMu.Lock()
		defer causeMu.Unlock()
		if active {
			report(row)
		}
	}
	s.mu.Lock()
	s.steeringEvidence = observeCause
	s.mu.Unlock()
	done, joined := make(chan struct{}), make(chan struct{})
	go func() {
		defer close(joined)
		select {
		case <-s.relay.Faulted():
			report("relay_failure")
		case <-done:
		}
	}()
	return func() {
		s.mu.Lock()
		s.steeringEvidence = nil
		s.mu.Unlock()
		close(done)
		<-joined
		causeMu.Lock()
		active = false
		causeMu.Unlock()
	}
}

func steeringRunTrialEndStop(ctx context.Context, launched []steering.Trial, modelChanged bool) string {
	if ctx.Err() != nil {
		return "interrupt"
	}
	return steering.TrialEndStop(launched, modelChanged)
}

// steeringTrialDiagnostic keeps collection errors visible when their trial is
// still scored. Subject text is masked before control characters are escaped.
// A diagnostic that cannot be written does not cost the trial its record.
func steeringTrialDiagnostic(out io.Writer, masker *record.Masker, credentialSeen func(string) bool, err error) {
	if err == nil {
		return
	}
	if out == nil {
		out = os.Stderr
	}
	text := err.Error()
	if masker.ClaudeCredential() != nil {
		text = masker.Mask(text)
	}
	withheld := "error text withheld: it holds the Claude credential"
	if credentialSeen != nil && credentialSeen(text) {
		text = withheld
	} else {
		text = grade.Escape(masker.Mask(text))
		// Defence in depth: masking only writes asterisks.
		if credentialSeen != nil && credentialSeen(text) {
			text = withheld
		}
	}
	if _, writeErr := fmt.Fprintf(out, "pql: steering trial: %s\n", text); writeErr != nil {
		return
	}
}

// steeringPromptCommit keeps pool allocation with the durable prompt mark.
type steeringPromptCommit struct {
	trials  *store.TrialStore
	path    string
	launch  store.LaunchRecord
	now     func() time.Time
	started *string
	sent    *bool
	stop    *steering.Stop
}

func (c *steeringPromptCommit) BeforeSend(session agent.SessionReport) error {
	if !slices.Contains(session.Models, c.launch.Model) {
		c.stop.Kind = "model_changed"
		return &steeringStopped{"model_changed"}
	}
	return nil
}

// StoreProcess persists LS32’s live identity before a prompt can take an index.
func (c *steeringPromptCommit) StoreProcess(pgid int, start string) error {
	if err := c.trials.WriteProcess(c.path, c.launch.Launch, store.ProcessRecord{PGID: uint64(pgid), Start: start}); err != nil {
		return &steeringEngineFault{err}
	}
	return nil
}

func (c *steeringPromptCommit) StorePromptSent() error {
	sequence, err := c.trials.ReadPools(c.path)
	if errors.Is(err, os.ErrNotExist) {
		sequence = store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}
	} else if err != nil {
		return &steeringEngineFault{err}
	}
	found := false
	for _, pool := range sequence.Pools {
		found = found || pool.CheckID == c.launch.CheckID && pool.Condition == c.launch.Condition
	}
	if !found {
		sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: c.launch.CheckID, Condition: c.launch.Condition, Sequence: sequence.Next})
		sequence.Next++
		if err := c.trials.WritePools(c.path, sequence); err != nil {
			return &steeringEngineFault{err}
		}
	}
	*c.started = c.now().UTC().Format(time.RFC3339)
	err = c.trials.WritePromptSent(c.path, store.PromptSent{Launch: c.launch.Launch, Index: c.launch.Index, Sent: *c.started})
	*c.sent = err == nil
	if err != nil {
		return &steeringEngineFault{err}
	}
	return nil
}

func steeringRunTrialFacts(trial steeringTrial, served, acceptable, forbidden []string, source *liveCommandSource, trials *store.TrialStore) (steering.TrialFacts, error) {
	return steeringTrialFacts(trial, served, acceptable, forbidden, source.streamMasker.Live(), trials.MaskArguments)
}
