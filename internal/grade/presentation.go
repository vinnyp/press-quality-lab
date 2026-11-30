package grade

import (
	"strings"

	"github.com/vinnyp/press-quality-lab/internal/collect"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

const beforeGate = "The run was rejected before confinement was checked."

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
	withdrawn := strictjson.Array{}
	for _, digest := range r.WithdrawalNote {
		withdrawn = append(withdrawn, digest)
	}
	return strictjson.Object{"report_version": "1", "host": host, "standing": standing, "baseline_standing": baseline, "withdrawn": withdrawn}
}

func (r Result) standingNotes() []string {
	if r.Standing.Standing == "" {
		return []string{beforeGate}
	}
	value := func(s *string) string {
		if s == nil {
			return "unread"
		}
		return *s
	}
	commit := func(s string) string {
		if s == "" || s == "unknown" {
			return "an unknown commit"
		}
		return s
	}
	notes := []string{}
	if r.Standing.Standing == "named" {
		commits := []string{}
		seen := map[string]bool{}
		matched := "were not"
		for _, p := range r.Standing.Promotions {
			if !seen[p.TestedCommit] {
				commits = append(commits, commit(p.TestedCommit))
				seen[p.TestedCommit] = true
			}
			if r.Host.OSBuild != nil && r.Host.Arch != nil && p.Build == *r.Host.OSBuild && p.Arch == *r.Host.Arch {
				matched = "were"
			}
		}
		notes = append(notes, "This macOS release ("+value(r.Host.OSVersion)+") is named: a submitted log of a full run of pql's confinement suite on it, which CI checked for form, backs this standing. Tested at "+strings.Join(commits, ", ")+" against this binary's "+commit(r.Standing.BinaryCommit)+". Neither standing shows operations a later release adds or refusals only the profile's text states. This machine's build and architecture "+matched+" among those tested.")
	} else {
		notes = append(notes, "This macOS release ("+value(r.Host.OSVersion)+", "+value(r.Host.OSBuild)+", "+value(r.Host.Arch)+") is not on pql's named list.")
	}
	if r.Standing.Cause != nil {
		if *r.Standing.Cause == "not_run" {
			notes = append(notes, beforeGate)
		} else {
			notes = append(notes, "Confinement could not be verified on this machine.")
		}
	} else if r.Standing.Standing == "flagged" {
		notes = append(notes, "This result rests on this machine's self-test. Neither standing shows operations a later release adds or refusals only the profile's text states. If this release has since been named in named/list.jsonl in the public repository, rebuild pql from main. To name it, see docs/promotion-guide.md.")
	}
	if r.BaselineStanding != "" && r.BaselineStanding != "no_entries" {
		baseline := r.BaselineStanding
		if baseline == "made_under_1_0" {
			baseline = "made under 1.0, standing not recorded"
		}
		notes = append(notes, "Baseline: "+baseline+".")
	}
	if len(r.WithdrawalNote) > 0 {
		notes = append(notes, "The named standing stored with the baseline rests on promotions since withdrawn: "+strings.Join(r.WithdrawalNote, ", ")+".")
	}
	return notes
}

func actionContext(result Result, checks []collect.Check, controls observe.Controls) record.ActionContext {
	context := record.ActionContext{Flagged: result.Standing.Standing == "flagged", InvocationCauses: map[string]string{}}
	if result.Standing.Cause != nil {
		context.GateCause = *result.Standing.Cause
		return context
	}
	for _, ch := range checks {
		if ch.Result.Reason != "network_unverifiable" {
			continue
		}
		cause := "confined_kill"
		if !controls.ConfinementApplied && controls.SandboxExecExit != nil {
			switch *controls.SandboxExecExit {
			case 65:
				cause = "invocation_rejected"
			case 71:
				cause = "nested_sandbox"
			default:
				cause = "not_applied"
			}
			context.InvocationCauses[ch.Plan.ID] = cause
			continue
		}
		// QH6: a missing marker reports the launcher's own exit, with the
		// scripted host's confinement control taking precedence over recording.
		for _, code := range []int{65, 71} {
			for _, inv := range ch.Invocations {
				exit := inv.Run.End.Code
				applied := inv.Run.Markers.Confinement
				if !controls.ConfinementApplied && controls.SandboxExecExit != nil {
					exit, applied = *controls.SandboxExecExit, false
				}
				if !applied && exit == code {
					if code == 65 {
						cause = "invocation_rejected"
					} else {
						cause = "nested_sandbox"
					}
					break
				}
			}
			if cause != "confined_kill" {
				break
			}
		}
		if cause == "confined_kill" {
			if !controls.ConfinementApplied {
				cause = "not_applied"
			}
			for _, inv := range ch.Invocations {
				if !inv.Run.Markers.Confinement {
					cause = "not_applied"
				}
			}
		}
		context.InvocationCauses[ch.Plan.ID] = cause
	}
	return context
}
