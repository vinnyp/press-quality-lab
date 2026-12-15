package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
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

func runSteering(o commandOptions, p grade.Planned, w *throwaway.Workspace, source *liveCommandSource, trials *store.TrialStore, path string, recovery store.Recovery, homeGuard func() (grade.LiveHomeGuard, error)) (result record.SteeringInput, err error) {
	ctx, stopSignals := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM, syscall.SIGHUP, syscall.SIGQUIT)
	defer stopSignals()
	data := p.SteeringScript
	a, err := newSteeringAgent(data)
	if err != nil {
		return result, err
	}
	var credentialSeen func(string) bool
	if scanner, ok := a.(agent.CredentialScanner); ok {
		credentialSeen = scanner.ContainsClaudeCredential
	}
	var script struct {
		Sampling json.RawMessage
		Launches []struct {
			Messages []struct {
				Calls            []json.RawMessage
				Rejected, Unsent []int
			}
		}
	}
	if err = json.Unmarshal(data, &script); err != nil {
		return result, err
	}
	sampling, ok := strictjson.Read(script.Sampling, strictjson.Bounds{Bytes: len(script.Sampling), Depth: 64, NumberChars: 128, ExponentDigits: 8}, nil)
	if !ok {
		return result, fmt.Errorf("invalid sampling")
	}
	snapshot, err := grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
	if err != nil {
		return result, err
	}
	result = record.SteeringInput{Agent: o.Agent, Tier: "scripted", Prompts: snapshot.Prompts, Pools: snapshot.Pools, Spent: "0", Disclosures: []string{}}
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
		if len(liveArray(stated["writers"])) > 0 {
			result.Disclosures = append(result.Disclosures, "writers_live")
		}
		for _, prompt := range result.Prompts {
			id, e := steering.PromptID(prompt.Name)
			if e != nil {
				err = errors.Join(err, e)
				continue
			}
			entries := []steering.Trial{}
			for _, pool := range result.Pools {
				if pool.CheckID == id && pool.Condition == prompt.Condition {
					for _, v := range pool.Observations {
						entries = append(entries, v.Trial)
					}
				}
			}
			if steering.Count(entries, prompt.Count, result.Tier).CertainP0 {
				result.Disclosures = append(result.Disclosures, "p0_until_renamed")
			}
			if result.FrozenAfter != nil {
				tools := snapshot.Forwarded
				acceptable := []string{}
				for _, v := range liveArray(liveObject(p.Subject["steering"])["prompts"]) {
					v := liveObject(v)
					if v["name"] == prompt.Name {
						acceptable = liveStrings(liveArray(v["acceptable"]))
					}
				}
				if !slices.ContainsFunc(acceptable, func(name string) bool { return slices.Contains(tools, name) }) {
					result.Disclosures = append(result.Disclosures, "acceptable_not_forwarded")
				}
			}
		}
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
	checkList := func(server *steeringGateway) ([]string, error) {
		f, names, e := steeringServed(server, steeringNow(o))
		if e != nil {
			return nil, e
		}
		if snapshot.Frozen == nil || f.Digest != snapshot.Frozen.Digest {
			if e = trials.WriteFrozen(path, f); e != nil {
				return nil, e
			}
			result.FrozenAfter = &f.Digest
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
		var engine *steeringEngineFault
		if errors.As(err, &engine) || !errors.As(err, &subject) {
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
		result.Stop.Kind = steering.BeforeLaunchStop(pools, "scripted", hasCap && wouldSpend.Cmp(cap) > 0)
		if result.Stop.Kind != "" {
			break
		}
		name := steering.NextPrompt(pools, "scripted")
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
		launch := store.LaunchRecord{Launch: snapshot.NextLaunch, SubjectFile: path, PlanDigest: digest, Prompt: name, CheckID: id, Condition: prompt.Condition, DeclaredCount: uint64(prompt.Count), Model: liveString(section["model"]), Sampling: script.Sampling, SubjectDigest: fmt.Sprintf("%x", source.mcpCopy.Sum), Index: uint64(index), WorstCase: worst, Agent: o.Agent, Status: "launched"}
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
		trialContext, cancelTrial := context.WithCancel(ctx)
		source.mu.Lock()
		source.steeringCancel = cancelTrial
		source.mu.Unlock()
		trial, e := runSteeringTrial(trialContext, a, steeringTrialOptions{Gateway: options, Launch: agent.LaunchOptions{Launch: launch.Launch, Prompt: name, BuildID: "pql"}, Prompt: promptObject, Steering: section, Live: live, BeforeAgent: func(server *steeringGateway) error { _, e := checkList(server); return e }, BeforeSend: func(session agent.SessionReport) error {
			if !slices.Contains(session.Models, launch.Model) {
				result.Stop.Kind = "model_changed"
				return &steeringStopped{"model_changed"}
			}
			sequence, e := trials.ReadPools(path)
			if errors.Is(e, os.ErrNotExist) {
				sequence = store.PoolSequence{Next: 1, Pools: []store.PoolEntry{}}
			} else if e != nil {
				return e
			}
			found := false
			for _, pool := range sequence.Pools {
				found = found || pool.CheckID == id && pool.Condition == prompt.Condition
			}
			if !found {
				sequence.Pools = append(sequence.Pools, store.PoolEntry{CheckID: id, Condition: prompt.Condition, Sequence: sequence.Next})
				sequence.Next++
				if e = trials.WritePools(path, sequence); e != nil {
					return e
				}
			}
			return nil
		}, StorePromptSent: func() error {
			started = steeringNow(o).UTC().Format(time.RFC3339)
			e = trials.WritePromptSent(path, store.PromptSent{Launch: launch.Launch, Index: uint64(index), Sent: started})
			promptSent = e == nil
			return e
		}, CredentialSeen: credentialSeen, BeforePromptReports: source.steeringReports, ReportBarrier: source.steeringReportBarrier, WatchReports: source.watchSteeringReports, Reports: source.steeringReports})
		cancelTrial()
		source.mu.Lock()
		source.steeringCancel = nil
		requestBound := source.requestBound
		source.mu.Unlock()
		if requestBound && promptSent {
			trial.Observations.End = "harness_stop"
			trial.Observations.Cost = nil
			trial.Observations.Evidence = append(trial.Observations.Evidence, "request_bound")
			e = nil
		}
		if ctx.Err() != nil {
			if promptSent {
				trial.Observations.End = "interrupt"
				trial.Observations.Cost = nil
				trial.Observations.Evidence = append(trial.Observations.Evidence, "operator_interrupt")
				e = nil
			} else {
				e = &agent.LaunchFailure{Row: "launch_interrupted", Cause: ctx.Err()}
			}
		}
		e = steeringTrialError(e, promptSent, &trial, source)
		if e != nil {
			if errors.As(e, &stopped) {
				launch.Status = "stopped"
				launch.Stop = &stopped.kind
				launch.Cost = trial.Session.Cost
				if launch.Cost != nil {
					charge, _ := new(big.Rat).SetString(*launch.Cost)
					totalSpent.Add(totalSpent, charge)
				}
			} else {
				var failure *agent.LaunchFailure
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
		facts, e := steeringTrialFacts(trial, names, promptTools[position].Acceptable, promptTools[position].Forbidden, source.streamMasker.Live())
		if e != nil {
			return result, e
		}
		decision, e := steering.DecideTrial(facts)
		if e != nil {
			return result, e
		}
		charged := worst
		if trial.Observations.Cost != nil {
			charged = *trial.Observations.Cost
		}
		charge, _ := new(big.Rat).SetString(charged)
		ownSpent.Add(ownSpent, charge)
		totalSpent.Add(totalSpent, charge)
		observation := store.ObservationRecord{Launch: launch.Launch, Prompt: name, CheckID: id, Condition: prompt.Condition, DeclaredCount: launch.DeclaredCount, PlanModel: launch.Model, Index: uint64(index), Agent: o.Agent, Started: started, Ended: steeringNow(o).UTC().Format(time.RFC3339), Tier: "scripted", Outcome: decision.Outcome, ErroredRow: decision.ErroredRow, End: decision.End, Calls: []store.TrialCall{}, FirstCall: decision.FirstCall, Refusals: &store.TrialRefusals{Undeclared: decision.Refusals.Undeclared, Cap: decision.Refusals.Cap}, Upstream: []store.TrialUpstream{}, Events: []store.TrialEvent{}, Models: facts.Models, Sampling: script.Sampling, SystemPrompt: "unknown", SubjectDigest: launch.SubjectDigest, CostReported: trial.Observations.Cost, CostCharged: charged}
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
		text, e := json.Marshal(struct {
			Text string `json:"text"`
		}{trial.Observations.Text})
		if e != nil {
			return result, e
		}
		lines := []store.TranscriptLine{{Seq: 0, Channel: "stdin", Value: text}}
		journalIndex := 0
		window := 0
		gone := false
		for mi, message := range trial.Observations.Messages {
			lines = append(lines, store.TranscriptLine{Seq: uint64(len(lines)), Channel: "stdout", Value: message.Value})
			input := script.Launches[trialOrdinal].Messages[mi]
			for ci := range input.Calls {
				if slices.Contains(input.Rejected, ci) || slices.Contains(input.Unsent, ci) || journalIndex >= len(trial.Journal) {
					continue
				}
				arrival := trial.Journal[journalIndex]
				fate := arrival.Outcome
				switch fate {
				case gateway.OutcomeRefusedOutsideForwardedSet:
					fate = "undeclared"
				case gateway.OutcomeRefusedAtCap:
					fate = "cap"
				}
				var ordinal any
				if fate != "undeclared" && fate != "cap" && !gone {
					window++
					ordinal = window
				}
				gone = gone || arrival.SubjectExited
				raw, e := json.Marshal(struct {
					Order      int             `json:"order"`
					Connection int             `json:"connection"`
					Name       string          `json:"name"`
					Arguments  json.RawMessage `json:"arguments"`
					Outcome    string          `json:"outcome"`
					Window     any             `json:"window"`
				}{journalIndex, 0, arrival.Tool, arrival.Arguments, fate, ordinal})
				if e != nil {
					return result, e
				}
				lines = append(lines, store.TranscriptLine{Seq: uint64(len(lines)), Channel: "journal", Value: raw})
				journalIndex++
			}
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
		result.Stop.Kind = steering.TrialEndStop(launched, steering.ServedModel(launch.Model, observation.Models) != launch.Model)
		if result.Stop.Kind != "" {
			break
		}
	}
	if result.Stop.Kind == "condition_changed" {
		snapshot, err = grade.ReadSteeringSnapshot(trials, path, p.Subject, sampling, o.Scope)
		if err != nil {
			return result, err
		}
		result.Prompts = snapshot.Prompts
		result.Pools = snapshot.Pools
	}
	return result, nil
}

func steeringTrialError(err error, promptSent bool, trial *steeringTrial, source *liveCommandSource) error {
	var engine *steeringEngineFault
	if errors.As(err, &engine) {
		return err
	}
	if err != nil && promptSent {
		trial.Observations.End = "harness_stop"
		trial.Observations.Evidence = append(trial.Observations.Evidence, "gateway_failure")
		if source.relay.Err() != nil {
			trial.Observations.Evidence = append(trial.Observations.Evidence, "relay_failure")
			source.steeringRelayEnded = true
		}
		return nil
	}
	return err
}
