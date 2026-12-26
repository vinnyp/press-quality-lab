package record

import "github.com/vinnyp/press-quality-lab/internal/plan"

// NextActions returns QE12's literal table; U18 attaches actions to judge results.
func NextActions() map[string]string {
	return map[string]string{
		"network_unverifiable": "The confinement ended the subject. Possible causes: a network request, a child process, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no child process.",
		"could_not_start":      "Check that the binary the subject file names is an executable for this machine.",
		"input_missing":        "For the planted secret: name the file the subject reads its secret from, its token, and a command that reads it, and check that the command reads it. For another check: supply what the check needs.",
		"precondition_unmet":   "For a generated check: discovery did not find every declared command, or could not read the help; fix the declared list or the binary. Otherwise: seed the data the check needs to exist.",
		"empty_target":         "Seed data the check can evaluate, or declare the bound, the exit codes or the free-of-writes command the probe needs.",
		"placeholder_unfilled": "Fill each placeholder the scorecard names, and classify each discovered command the file does not declare.",
		"computation_failed":   "Run the computation by hand on the pristine seed and make it print exactly one JSON value within its budget, without anything its confinement refuses.",
		"earlier_step_failed":  "Fix the first step of the runbook that was not held.",
		"harness_fault":        "Rerun. If it repeats, report it with the stored record: the engine or the host failed, not the subject. When a stream was cut, the output passed the 1 MiB the engine keeps.",
		"no_evidence":          "Report it with the stored record: the engine fixed a check it did not observe.",
		"scope_not_requested":  "Request a scope that includes the dimension. For `cli-mcp-parity`, no scope includes it in this version.",
	}
}

// Cause names the closed QE12 gate and invocation causes.
type Cause string

const (
	NotRun               Cause = "not_run"
	NotMacOS             Cause = "not_macos"
	ProfileRejected      Cause = "profile_rejected"
	NestedSandbox        Cause = "nested_sandbox"
	NotApplied           Cause = "not_applied"
	SelfTestArchitecture Cause = "self_test_architecture"
	SelfTestFailed       Cause = "self_test_failed"
	InvocationRejected   Cause = "invocation_rejected"
	ConfinedKill         Cause = "confined_kill"
)

// ActionContext supplies grade-time causes without a dependency on standing.
type ActionContext struct {
	RowResults       map[string]Resolution
	ProbeChecks      map[string]plan.Check
	ProbeResults     map[string]Resolution
	LiveResults      map[string]Resolution
	GateCause        Cause
	InvocationCauses map[string]Cause
	Flagged          bool
}

// GateActions is QE12's closed gate-cause table.
func GateActions() map[string]string {
	return map[string]string{
		"not_macos":              "Grade on macOS. This version supports no other system.",
		"profile_rejected":       "This macOS release does not accept pql's confinement profile, and naming the release cannot fix that. Grade on a release that accepts it.",
		"nested_sandbox":         "pql is running inside a sandbox that forbids another. Run it from an ordinary terminal session.",
		"not_applied":            "Rerun. If it repeats, report it with the stored record.",
		"self_test_architecture": "Grade on an arm64 Mac.",
		"self_test_failed":       "Report it with the stored record and the self-test's report on standard error: confinement could not be verified on this machine.",
	}
}

// InvocationActions is QE12's closed invocation-cause table.
func InvocationActions() map[string]string {
	gate := GateActions()
	return map[string]string{
		"invocation_rejected": "Report it with the stored record: this release accepted pql's profile at the gate but not this invocation's rendering.",
		"nested_sandbox":      gate["nested_sandbox"],
		"not_applied":         gate["not_applied"],
		"confined_kill":       "The confinement ended the subject. Possible causes: a network request, another program it started, another refused operation, or an external kill. Check that the command has an offline setting that keeps it off the network, and that it starts no other program: a command that does cannot be measured here. The macOS log may name the refused operation: `log show --last 5m --predicate 'subsystem == \"com.apple.sandbox.reporting\"'`.",
	}
}
