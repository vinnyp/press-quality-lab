package grade

import (
	"fmt"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// Report is the QE23 snapshot; zero Result means host facts have not been read.
func (r Result) Report() strictjson.Object {
	var host, standing any = "not_determined", "not_determined"
	var baseline any
	if r.Standing.Standing != "" {
		host, standing = r.Host.recordFields(), r.Standing.document()
	}
	if r.BaselineStanding != "" && r.BaselineStanding != "no_entries" {
		baseline = r.BaselineStanding
	}
	mode := r.Mode
	if mode == "" {
		mode = "not_determined"
	}
	var refusal any
	if r.Refusal != nil {
		refusal = r.Refusal
	}
	if r.Standing.Standing == "none" {
		standing = "none"
	}
	var listed any
	if r.Listed != nil {
		listed = r.Listed
	}
	var offline any
	if mode == "offline" && r.Offline != nil {
		offline = r.Offline
	}
	var rules any
	if r.Rules != nil {
		rules = r.Rules.Document()
	}
	report := strictjson.Object{"rules": rules, "offline": offline, "report_version": "6", "listed": listed, "mode": mode, "live": liveReportValue(r.Live), "refusal": refusal, "host": host, "standing": standing, "baseline_standing": baseline}
	if mode == "live" || mode == "replay" {
		if r.Standing.Standing != "" {
			report["standing"] = "none"
		}
		if baseline != nil {
			report["baseline_standing"] = "none"
		}
	}
	if mode != "live" && mode != "replay" {
		delete(report, "standing")
		delete(report, "baseline_standing")
	}
	if mode == "offline" && offline == nil {
		report["offline"] = emptyOffline()
	}
	if r.Mode == "live" && r.SteeringRequested {
		report["steering"] = nil
		if steering := r.recoveryReport(); steering != nil {
			report["steering"] = steering
		}
		if r.Steering != nil {
			report["steering"] = r.Steering
		}
	}
	return report
}

// rejectionNotes implements QE23's text before any scorecard is available.
func (r Result) rejectionNotes() []string {
	if r.Mode == "live" || r.Mode == "replay" {
		return []string{}
	}
	return r.standingNotes()
}

func (r Result) standingNotes() []string {
	if r.Mode != "live" && r.Mode != "replay" {
		return []string{}
	}
	if r.Mode == "live" || r.Mode == "replay" {
		subject := "The subject and its computations ran"
		if scope := subjectArray(r.statedPlan["scope"]); len(scope) == 1 && scope[0] == "steering" {
			subject = "The subject ran"
		}
		note := "This grade ran without confinement. " + subject + " with your privileges, in a fresh home set by environment only."
		if r.Mode == "live" && r.SteeringRequested && subjectObject(r.statedPlan["steering"])["agent"] == "claude-code" {
			note += " Claude Code also ran unconfined, with your Claude credential, once for each trial."
		}
		notes := []string{note}
		if r.BaselineLane != "" {
			notes = append(notes, "Baseline lane: "+r.BaselineLane+".")
		}
		return notes
	}
	return []string{}
}

func actionContext(result Result, checks []collect.Check, controls observe.Controls) record.ActionContext {
	context := record.ActionContext{Flagged: result.Standing.Standing == "flagged", InvocationCauses: map[string]record.Cause{}}
	context.OfflineChecks = map[string]record.OfflineCheck{}
	context.RowResults = map[string]record.Resolution{}
	for _, ch := range checks {
		context.RowResults[ch.Plan.ID] = record.Resolution{Result: ch.Result}
	}
	context.ProbeChecks = map[string]plan.Check{}
	context.ProbeResults = map[string]record.Resolution{}
	for _, ch := range checks {
		if ch.Plan.Mode.IsLive() {
			continue
		}
		facts := record.OfflineCheck{Result: ch.Result, Statements: ch.Plan.Remote.Reasons}
		if ch.Plan.Preimage["probe"] == "discovery" && ch.Discovery != nil {
			facts.Statements = record.DiscoveryStatements(ch.Plan.Subject, ch.Discovery.UndeclaredNames)
		}
		context.OfflineChecks[ch.Plan.ID] = facts
		switch ch.Plan.Preimage["probe"] {
		case "unknown_flag", "flag_named", "long_argument", "refusal":
			context.ProbeChecks[ch.Plan.ID] = ch.Plan
			context.ProbeResults[ch.Plan.ID] = record.Resolution{Result: ch.Result}
		}
	}
	if result.Mode == "live" || result.Mode == "replay" {
		context.LiveResults = map[string]record.Resolution{}
		for _, check := range checks {
			context.LiveResults[check.Plan.ID] = record.Resolution{Result: check.Result}
		}
		return context
	}
	if result.Standing.Cause != nil {
		context.GateCause = record.Cause(*result.Standing.Cause)
		return context
	}
	for _, ch := range checks {
		if ch.Result.Reason != "network_unverifiable" {
			continue
		}
		cause := record.ConfinedKill
		if ch.Result.Level != 7 {
			cause = record.NotApplied
			runs := decide.ConfinementInvocations(ch.Plan, decide.Evidence{Invocations: ch.Invocations, Captures: ch.Captures})
			for _, code := range []int{65, 71} {
				for _, inv := range runs {
					if !inv.Run.Markers.Confinement && inv.Run.End.Code == code {
						if code == 65 {
							cause = record.InvocationRejected
						} else {
							cause = record.NestedSandbox
						}
						break
					}
				}
				if cause != record.NotApplied {
					break
				}
			}
		}
		context.InvocationCauses[ch.Plan.ID] = cause
	}
	return context
}

func liveReportValue(v strictjson.Object) any {
	if v == nil {
		return nil
	}
	return strictjson.Object{"grade_id": v["grade_id"], "summary": v["summary"]}
}

// planNotices returns KTD15's notices for a stated steering plan: the real
// spending limit, which the approval string cannot show (its totals leave out the
// steering figures), and a missing Claude credential. They go to standard
// error only and name the variable, never a value.
func planNotices(doc strictjson.Object, claudeEnv string, claudeSet bool) []string {
	block := subjectObject(doc["steering"])
	if block == nil {
		return nil
	}
	capText := "no cap"
	if block["cap"] != nil {
		capText = fmt.Sprintf("cap %v", block["cap"])
	}
	line := fmt.Sprintf("Spending limit for this approval: %s, worst case %v, subject API calls at most %v. The calls and cost in the approval string do not include these steering limits: they are 0:0 for the scope steering alone and count only the other scopes otherwise.", capText, block["worst_case"], block["subject_calls_max"])
	if block["cap"] == nil {
		line += " This plan cannot be graded non-interactively. To grade without a prompt, state a new plan with --steering-cap and approve that plan."
	}
	notes := []string{line}
	if claudeEnv != "" && !claudeSet {
		notes = append(notes, "The Claude credential variable "+claudeEnv+" is unset or empty. The approval will accept any Claude credential.")
	}
	return notes
}

// setupNotice is KTD15's third notice: a first run that stored the subject's
// tool list and stopped with condition_changed is a successful setup. A later
// run that finds a changed list had a stored list before it (FrozenBefore).
func setupNotice(in record.SteeringInput) []string {
	if in.Stop.Kind != "condition_changed" || in.FrozenBefore != nil || in.FrozenAfter == nil {
		return nil
	}
	return []string{"Setup succeeded: the subject's tool list is stored and no trial ran. State a new plan, review it, and approve that."}
}
