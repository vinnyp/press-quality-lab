// Package collect owns the untagged collection sequence.
package collect

import (
	"errors"
	"reflect"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Check pairs a planned check with its resolution.
type Check struct {
	KeyLeak *observe.KeyLeakFacts
	Plan    plan.Check
	Result  decide.Result
	// BeforeOverride preserves QA7 standing when an early end applies QS5/QD3.
	BeforeOverride decide.Result
	Invocations    []observe.Invocation
	Captures       []observe.Invocation
	Discovery      *decide.Discovery
}

// Collect resolves every check.
// Discovery runs first so level 3 and the final override share its facts.
// Runbook checks share each step run and resolve before the final overrides.
func Collect(p plan.Plan, source observe.Source, options ...Options) ([]Check, error) {
	var o Options
	if len(options) > 0 {
		o = options[0]
	}
	return collectWithOptions(p, source, o)
}

func collect(p plan.Plan, source observe.Source, resolve func(plan.Check, observe.Controls, decide.Evidence) decide.Result, options Options) (checks []Check, err error) {
	prepared := newHomeSource(p, source, options)
	defer func() { err = errors.Join(err, prepared.close()) }()
	return collectPrepared(p, prepared, resolve)
}
func collectPrepared(p plan.Plan, source *homeSource, resolve func(plan.Check, observe.Controls, decide.Evidence) decide.Result) ([]Check, error) {
	p.Checks = append([]plan.Check(nil), p.Checks...)
	p.Runbooks = append([]plan.Runbook(nil), p.Runbooks...)
	for i := range p.Runbooks {
		p.Runbooks[i].Steps = append([]plan.Step(nil), p.Runbooks[i].Steps...)
	}
	// QE3, QA7: validate the entire schedule before discovery can serve a key.
	scheduledAtStart := map[int]bool{}
	for _, book := range p.Runbooks {
		var context plan.Check
		contextSet := false
		for _, step := range book.Steps {
			for _, i := range step.Required {
				scheduledAtStart[i] = true
				if !contextSet {
					context = p.Checks[i]
					contextSet = true
				}
			}
		}
		for _, step := range book.Steps {
			if err := decide.MayPlanServe(context, step.Key, p.Scopes); err != nil {
				return nil, err
			}
		}
	}
	for i, ch := range p.Checks {
		if ch.Preimage["probe"] == nil && ch.Preimage["family"] == nil && !scheduledAtStart[i] {
			return nil, &plan.Fault{Rule: "QA7", Cause: "unscheduled authored check"}
		}
		for _, key := range ch.Keys {
			if err := decide.MayPlanServe(ch, key, p.Scopes); err != nil {
				return nil, err
			}
		}
	}

	controls, err := source.Controls()
	if err != nil {
		return nil, err
	}
	var discovery *decide.Discovery
	checks := make([]Check, len(p.Checks))
	decided := func() []Check {
		var done []Check
		for _, ch := range checks {
			if ch.Plan.ID != "" || ch.Plan.Subject != nil {
				ch.Result = decide.FinalOverride(ch.Plan, ch.Result)
				ch.Result = decide.DiscoveryOverride(ch.Plan, ch.Result, discovery)
				done = append(done, ch)
			}
		}
		return done
	}
	membership := map[string]bool{}
	earlier := map[string]decide.Result{}
	scheduled := map[int]bool{}
	for _, book := range p.Runbooks {
		for _, step := range book.Steps {
			for _, i := range step.Required {
				membership[p.Checks[i].ID] = !p.Checks[i].Remote.LeftOut
				scheduled[i] = true
			}
			for _, id := range step.Outside {
				membership[id] = false
			}
		}
	}
	var exchangeReads []observe.Invocation
	serve := func(key plan.Object, ch plan.Check) (observe.Invocation, error) {
		if err := decide.MayServe(ch, key, p.Scopes); err != nil {
			return observe.Invocation{}, err
		}
		budget := invocationBudget(ch, key)
		if key["computation"] != nil {
			found := false
			for _, comp := range decide.Computations(ch) {
				if reflect.DeepEqual(comp["argv"], key["computation"]) {
					budget = comp["budget_seconds"]
					found = true
					break
				}
			}
			if !found {
				panic("QA6: unmatched computation key")
			}
		}
		seconds := 0
		if n, ok := budget.(strictjson.Number); ok {
			var err error
			seconds, err = strconv.Atoi(string(n))
			if err != nil {
				panic("QA7: invalid planned budget")
			}
		}
		source.checks[ch.ID] = ch
		run, err := source.Observe(map[string]any(key), observe.Spec{BudgetSeconds: seconds, CheckID: ch.ID, Preimage: map[string]any(ch.Preimage), ExchangeReads: exchangeReads})
		if err != nil {
			return observe.Invocation{}, err
		}
		if err := observe.ValidateCounts(run, decide.CommonCheck(ch).Preimage["probe"] == "byte_bound"); err != nil {
			return observe.Invocation{}, err
		}
		return observe.Invocation{Key: map[string]any(key), Run: run}, nil
	}
	recordingBound := func() bool {
		if bound, ok := source.source.(interface{ RecordingBound() bool }); ok {
			return bound.RecordingBound()
		}
		return false
	}
	var syncRuns syncCollection
	// QL35: seed_records precedes the first subject process and is shared by
	// every record check, in both live and replay collection.
	for _, ch := range p.Checks {
		if !ch.Mode.IsLive() || ch.Preimage["family"] != "sync" {
			continue
		}
		for _, comp := range decide.Computations(ch) {
			key := plan.Object{"words": nil, "computation": comp["argv"], "home": "scratch", "runbook": nil, "step": nil}
			if decide.MayServe(ch, key, p.Scopes) != nil {
				continue
			}
			inv, e := serve(key, ch)
			if e != nil {
				return nil, e
			}
			syncRuns.seed = &inv
		}
		if syncRuns.seed != nil {
			break
		}
	}
	for i := range p.Checks {
		if decide.CommonCheck(p.Checks[i]).Preimage["probe"] == "discovery" {
			var keys []plan.Object
			discovery, keys, err = walk(p.Checks[i], controls, source, p.Scopes)
			if err != nil {
				return nil, err
			}
			p.Checks[i].Keys = keys
			break
		}
	}
	if discovery != nil {
		plan.ApplyHelpStatements(&p, discovery.Help)
	}
	finish := func(i int, facts decide.Evidence) error {
		facts.RecordingBound = recordingBound()
		ch := p.Checks[i]
		result := resolve(ch, controls, facts)
		if result.Fault != nil {
			return result.Fault
		}
		if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && (ch.Preimage["probe"] == "search" || ch.Preimage["probe"] == "enumeration" || ch.Preimage["probe"] == "nonsense") {
			ch.Keys = nil
			for _, inv := range facts.Invocations {
				ch.Keys = append(ch.Keys, plan.Object(inv.Key))
			}
		}
		checks[i] = Check{Plan: ch, Result: result, BeforeOverride: result, Invocations: facts.Invocations, Captures: facts.Captures}
		if decide.CommonCheck(ch).Preimage["probe"] == "discovery" {
			checks[i].Discovery = discovery
		}
		earlier[ch.ID] = result
		return nil
	}
	// QL43: a generated MCP server ends before the next family or runbook.
	mcpRunning := false
	closeMCP := func() error {
		if !mcpRunning {
			return nil
		}
		mcpRunning = false
		if c, ok := source.source.(interface{ CloseMCP() error }); ok {
			return c.CloseMCP()
		}
		return nil
	}
	probeRuns := map[string]observe.Invocation{}
	syncEnumeration := hasSyncEnumeration(p)
	// QP1's probes keep their existing serving procedure and order.
	for i, ch := range p.Checks {
		if ch.Remote.LeftOut || scheduled[i] || ch.Mode.IsLive() && ch.Preimage["family"] == "key_leak" {
			continue
		}
		if ch.Mode.IsLive() {
			if ch.Preimage["family"] == "mcp" {
				mcpRunning = true
			} else if err := closeMCP(); err != nil {
				return decided(), err
			}
		}
		if ch.Mode.IsLive() && !recordingBound() {
			if fault := decide.LiveDecisionFault(ch); fault != nil {
				return decided(), fault
			}
		}
		facts := decide.Evidence{Discovery: discovery, Membership: membership, Earlier: earlier, RecordingBound: recordingBound()}
		if decide.CommonCheck(ch).Preimage["probe"] == "discovery" && discovery != nil {
			facts.Invocations = discovery.Invocations
		}
		enumerate := ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && syncEnumeration && syncEnumerationRunnable(ch, controls, facts)
		if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "run" && mayInvoke(ch, controls, facts) {
			if enumerate && discoveryObject(ch.Preimage["parameters"])["enumeration"] != nil {
				syncRuns.enumerations, err = collectEnumeration(ch, "before", serve)
				if err != nil {
					return decided(), err
				}
			}
		}
		if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] != "run" {
			if syncRuns.run != nil {
				facts.Captures = append(facts.Captures, *syncRuns.run)
			}
			if syncRuns.seed != nil {
				facts.Captures = append(facts.Captures, *syncRuns.seed)
			}
		}
		if ch.Mode.IsLive() && ch.Preimage["family"] == "source_label" && ch.Preimage["probe"] == "store" && syncRuns.run != nil {
			facts.Captures = append(facts.Captures, *syncRuns.run)
		}
		if decide.CommonCheck(ch).Preimage["probe"] != "discovery" && mayInvoke(ch, controls, facts) {
			if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "search" {
				sample, ok := decide.SyncSearchSample(ch, facts)
				if ok {
					for i, row := range sample {
						inv, e := serve(decide.SyncSearchKey(ch, row.Value, i+1, false), ch)
						if e != nil {
							return decided(), e
						}
						facts.Invocations = append(facts.Invocations, inv)
					}
				}
			} else if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "nonsense" {
				inv, e := serve(decide.SyncSearchKey(ch, "zq-pql-no-such-record-7b3e", 1, true), ch)
				if e != nil {
					return decided(), e
				}
				facts.Invocations = append(facts.Invocations, inv)
			} else if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "completeness" {
				if syncRuns.list != nil {
					facts.Invocations = append(facts.Invocations, *syncRuns.list)
				}
			} else if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" && ch.Preimage["probe"] == "enumeration" {
				facts.Invocations = append(facts.Invocations, syncRuns.enumerations...)
				if syncRuns.list != nil {
					facts.Invocations = append(facts.Invocations, *syncRuns.list)
				}
			} else {
				for _, key := range ch.Keys {
					shared := decide.ArgumentProbe(ch)
					var inv observe.Invocation
					var found bool
					cacheKey := ""
					if shared {
						cacheKey = string(strictjson.Write(plan.Array{ch.Preimage["words"], key}))
						inv, found = probeRuns[cacheKey]
					}
					if !shared || !found {
						var err error
						inv, err = serve(key, ch)
						if err != nil {
							return decided(), err
						}
						if shared {
							probeRuns[cacheKey] = inv
						}
					}
					facts.Invocations = append(facts.Invocations, inv)
				}
			}
		}
		if decide.RefusalProbe(ch) {
			facts.Refusal = &source.refusalState(ch.ID).facts
			if err := source.finishRefusal(ch.ID); err != nil {
				return decided(), err
			}
		}
		if ch.Mode.IsLive() && ch.Preimage["family"] == "sync" {
			if ch.Preimage["probe"] == "list" && len(facts.Invocations) > 0 {
				syncRuns.list = &facts.Invocations[0]
			}
			if ch.Preimage["probe"] == "run" && len(facts.Invocations) > 0 {
				syncRuns.run = &facts.Invocations[0]
				if enumerate && discoveryObject(ch.Preimage["parameters"])["enumeration"] != nil {
					after, e := collectEnumeration(ch, "after", serve)
					if e != nil {
						return decided(), e
					}
					syncRuns.enumerations = append(syncRuns.enumerations, after...)
				}
			}
		}
		if err := finish(i, facts); err != nil {
			return decided(), err
		}
	}
	if err := closeMCP(); err != nil {
		return decided(), err
	}
	for _, book := range p.Runbooks {
		serverStarted := false
		var captures []observe.Invocation
		if syncRuns.seed != nil {
			captures = append(captures, *syncRuns.seed)
		}
		var previous []string
		var context plan.Check
		for _, step := range book.Steps {
			if len(step.Required) > 0 {
				context = p.Checks[step.Required[0]]
				break
			}
		}
		for stepIndex, step := range book.Steps {
			stopped := decide.Stopped(previous, earlier, membership)
			facts := decide.Evidence{Discovery: discovery, Membership: membership, Earlier: earlier, Captures: captures}
			eligible := map[int]bool{}
			for _, i := range step.Required {
				if ch := p.Checks[i]; ch.Mode.IsLive() && !recordingBound() {
					if fault := decide.LiveDecisionFault(ch); fault != nil {
						return decided(), fault
					}
				}
				eligible[i] = !p.Checks[i].Remote.LeftOut && decide.BeforeRunbookInvocation(p.Checks[i], controls, facts).Level == 0
			}
			var stepRun *observe.Invocation
			var serverStart *observe.Invocation
			if len(step.Required) == 0 && !step.Remote.LeftOut && !step.Remote.Unstated && (context.Mode.IsLive() || laterOfflineCheckNeeds(book, stepIndex, p.Checks)) {
				bookName, bookOK := step.Key["runbook"].(string)
				stepName, stepOK := step.Key["step"].(string)
				if context.Mode.IsLive() && step.Key["kind"] == "tool_call" {
					bookName, stepName = authoredToolStep(context.Subject, step.Key)
					bookOK, stepOK = true, true
				}
				if !bookOK || !stepOK {
					panic("QA7: invalid step key")
				}
				ch := plan.Check{Mode: context.Mode, ID: "runbook:" + bookName + ":step:" + stepName, Subject: context.Subject, Seed: context.Seed, Scopes: p.Scopes, Keys: []plan.Object{step.Key}, Preimage: plan.Object{"probe": nil, "runbook": step.Key["runbook"], "step": step.Key["step"], "words": step.Key["words"], "earlier": plan.Array{}, "expected": nil, "budget_seconds": step.BudgetSeconds, "offline_args": step.OfflineArgs, "env": step.Env}}
				if context.Mode.IsLive() {
					ch.Preimage["family"] = nil
					ch.Preimage["invocation"] = plan.Object{"words": step.Key["words"], "args": plan.Array{}}
					ch.Preimage["runbook"], ch.Preimage["step"] = bookName, stepName
					if step.Key["kind"] == "tool_call" {
						ch.Preimage["invocation"] = plan.Object{"tool": step.Key["tool"], "arguments": step.Key["arguments"]}
					}
					delete(ch.Preimage, "words")
					delete(ch.Preimage, "offline_args")
				}
				if decide.StepRuns(decide.StepFacts{Stopped: stopped, Controls: controls, Check: &ch}) {
					serverMayCall := true
					if context.Mode.IsLive() && step.Key["kind"] == "tool_call" && !serverStarted {
						start := discoveryObject(step.Key["start"])
						inv, err := serve(start, ch)
						if err != nil {
							return decided(), err
						}
						serverStart = &inv
						serverStarted, mcpRunning = true, true
						startFacts := facts
						startFacts.Invocations = []observe.Invocation{inv}
						serverMayCall = decide.RunbookServerMayCall(ch, controls, startFacts)
					}
					if serverMayCall {
						inv, err := serve(step.Key, ch)
						if err != nil {
							return decided(), err
						}
						stepRun = &inv
						serverStarted = serverStarted || context.Mode.IsLive() && step.Key["kind"] == "tool_call"
						mcpRunning = mcpRunning || serverStarted
					}
				}
			} else {
				for _, i := range step.Required {
					if eligible[i] {
						if p.Checks[i].Mode.IsLive() && step.Key["kind"] == "tool_call" && !serverStarted {
							start := discoveryObject(step.Key["start"])
							inv, err := serve(start, p.Checks[i])
							if err != nil {
								return decided(), err
							}
							serverStart = &inv
							serverStarted = true
							mcpRunning = true
							startFacts := facts
							startFacts.Invocations = []observe.Invocation{inv}
							if !decide.RunbookServerMayCall(p.Checks[i], controls, startFacts) {
								break
							}
						}
						inv, err := serve(step.Key, p.Checks[i])
						if err != nil {
							return decided(), err
						}
						stepRun = &inv
						break
					}
				}
			}
			var computations []observe.Invocation
			for _, i := range step.Required {
				if p.Checks[i].Remote.LeftOut {
					continue
				}
				ch := p.Checks[i]
				own := facts
				if serverStart != nil {
					own.Invocations = []observe.Invocation{*serverStart}
				}
				if stepRun != nil {
					own.Invocations = append(own.Invocations, *stepRun)
					if eligible[i] && decide.BeforeComputations(ch, controls, own).Level == 0 {
						for _, comp := range decide.Computations(ch) {
							var key plan.Object
							for _, k := range ch.Keys {
								if reflect.DeepEqual(k["computation"], comp["argv"]) {
									key = k
									break
								}
							}
							if key == nil {
								panic("QA6: missing computation key")
							}
							var found *observe.Invocation
							for j := range computations {
								if reflect.DeepEqual(computations[j].Key, map[string]any(key)) {
									found = &computations[j]
									break
								}
							}
							if found == nil {
								exchangeReads = decide.ComputationExchanges(ch, map[string]any(key), own)
								inv, err := serve(key, ch)
								exchangeReads = nil
								if err != nil {
									return decided(), err
								}
								computations = append(computations, inv)
								found = &computations[len(computations)-1]
							}
							// Equal precondition and expected computations remain one own invocation.
							duplicate := false
							for _, inv := range own.Invocations {
								duplicate = duplicate || reflect.DeepEqual(inv.Key, found.Key)
							}
							if !duplicate {
								own.Invocations = append(own.Invocations, *found)
							}
						}
					}
				}
				if err := finish(i, own); err != nil {
					return decided(), err
				}
			}
			if serverStart != nil {
				captures = append(captures, *serverStart)
			}
			if stepRun != nil {
				captures = append(captures, *stepRun)
			}
			for _, i := range step.Required {
				previous = append(previous, p.Checks[i].ID)
			}
			previous = append(previous, step.Outside...)
		}
		if serverStarted {
			if err := closeMCP(); err != nil {
				return decided(), err
			}
		}
		if len(book.Steps) > 0 {
			bookName := homeText(book.Steps[0].Key["runbook"])
			if context.Mode.IsLive() && book.Steps[0].Key["kind"] == "tool_call" {
				bookName, _ = authoredToolStep(context.Subject, book.Steps[0].Key)
			}
			if err := source.finishBook(bookName); err != nil {
				return decided(), err
			}
		}
	}
	for i, ch := range p.Checks {
		if !ch.Mode.IsLive() || ch.Preimage["family"] != "key_leak" {
			continue
		}
		var scan observe.KeyLeakFacts
		if scanner, ok := source.source.(interface {
			KeyLeakEvidence() (observe.KeyLeakFacts, error)
		}); ok {
			var err error
			scan, err = scanner.KeyLeakEvidence()
			if err != nil {
				return decided(), err
			}
		}
		facts := decide.Evidence{Discovery: discovery, Membership: membership, Earlier: earlier, KeyLeak: &scan}
		if err := finish(i, facts); err != nil {
			return decided(), err
		}
		checks[i].KeyLeak = &scan
	}
	for i := range checks {
		checks[i].Result = decide.FinalOverride(checks[i].Plan, checks[i].Result)
		checks[i].Result = decide.DiscoveryOverride(checks[i].Plan, checks[i].Result, discovery)
	}
	return decided(), nil
}

// Build fixes the complete plan before asking the source for any facts.
func Build(in plan.Input, source observe.Source) ([]Check, error) {
	p, err := plan.Build(in)
	if err != nil {
		return nil, err
	}
	return Collect(p, source)
}

// QO8 permits a shared earlier call only for a check whose calls may run.
func laterOfflineCheckNeeds(book plan.Runbook, index int, checks []plan.Check) bool {
	for _, step := range book.Steps[index+1:] {
		for _, i := range step.Required {
			if !checks[i].Remote.LeftOut && !checks[i].Remote.Unstated {
				return true
			}
		}
	}
	return false
}
