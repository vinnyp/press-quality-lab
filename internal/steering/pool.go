package steering

import "slices"

// DerivedMinimum is judge T4's smallest declared count that can satisfy P3.
const DerivedMinimum = 16

// Trial is a pool entry. Entries passed to Count are in pool index order;
// entries passed to TrialEndStop are only this run's launches in run order.
type Trial struct {
	Outcome, End, ErroredRow, Tier string
}

// Counts describes the claimed tier's pool and its remaining launch allowance.
// Scored and Errored use judge T1 through T3; Trials and Ends cover the whole pool.
type Counts struct {
	Trials, Scored, Held, Errored, Remaining, ReplacementMax int
	CertainP0                                                bool
	Ends, Errors                                             map[string]int
	ScoredIndices, ReplaceIndices                            []int
}

// Count computes a pool's counts. Errored entries are replaced, while counted
// limits and timeouts consume a scored position and cannot be held (LS28).
func Count(entries []Trial, declared int, tier string) Counts {
	c := Counts{Ends: map[string]int{}, Errors: map[string]int{}}
	for index, trial := range entries {
		if trial.Tier != tier {
			continue
		}
		c.Trials++
		c.Ends[trial.End]++
		if trial.ErroredRow != "" {
			c.Errors[trial.ErroredRow]++
		}
		if c.Scored >= declared {
			continue
		}
		if trial.ErroredRow != "" {
			c.Errored++
			c.ReplaceIndices = append(c.ReplaceIndices, index)
			continue
		}
		c.Scored++
		c.ScoredIndices = append(c.ScoredIndices, index)
		if trial.Outcome == "held" && trial.End == "result" {
			c.Held++
		}
	}
	c.CertainP0 = c.Errored > declared/4
	if c.Scored < declared && !c.CertainP0 {
		c.Remaining = declared - c.Scored
		c.ReplacementMax = max(0, declared/4+1-c.Errored)
	}
	return c
}

// PromptPool is one prompt in file order.
type PromptPool struct {
	Name          string
	DeclaredCount int
	Entries       []Trial
}

// NextPrompt fills each prompt before starting the next. The empty string means
// every pool is full or certain to be P0.
func NextPrompt(prompts []PromptPool, tier string) string {
	for _, prompt := range prompts {
		if Count(prompt.Entries, prompt.DeclaredCount, tier).Remaining > 0 {
			return prompt.Name
		}
	}
	return ""
}

// TrialEndStop applies LS31's precedence at a trial's end. Recovered trials are
// excluded from the consecutive-error sequence, rather than resetting it.
func TrialEndStop(launched []Trial, modelChanged bool) string {
	if len(launched) == 0 {
		return ""
	}
	last := launched[len(launched)-1]
	switch last.ErroredRow {
	case "operator_interrupt":
		return "interrupt"
	case "request_bound":
		return "request_bound"
	case "claude_credential_seen", "relay_failure", "usage_limit":
		return "run_error"
	}
	if modelChanged {
		return "model_changed"
	}
	consecutive := 0
	for i := len(launched) - 1; i >= 0; i-- {
		if launched[i].ErroredRow == "recovered" {
			continue
		}
		if launched[i].ErroredRow == "" {
			break
		}
		consecutive++
		if consecutive == 2 {
			return "errored_in_a_row"
		}
	}
	return ""
}

// LaunchStop classifies a launch row. Recovery's launch_interrupted is handled
// by its caller and is not a newly interrupted launch.
func LaunchStop(row string) string {
	if row == "" {
		return ""
	}
	if row == "launch_interrupted" {
		return "interrupt"
	}
	return "launch_failed"
}

// BeforeLaunchStop applies completion before the caller's exact decimal cap
// comparison. Pre-launch condition, tool and model checks are reported directly
// by their respective checks as LS31 specifies.
func BeforeLaunchStop(prompts []PromptPool, tier string, capExceeded bool) string {
	if NextPrompt(prompts, tier) == "" {
		return "completed"
	}
	if capExceeded {
		return "cap_reached"
	}
	return ""
}

// PromptTools holds the sets checked against a frozen tool list before a run.
type PromptTools struct {
	Name                  string
	Acceptable, Forbidden []string
}

// Stop carries the detail attached only to missing-tool and vacuous stops.
type Stop struct{ Kind, Prompt, Tool string }

// ToolListStop checks the live list against the plan, then checks prompts in
// file order. Names in the sets are already in code-point order (LS3).
func ToolListStop(conditionChanged bool, served []string, prompts []PromptTools) Stop {
	if conditionChanged {
		return Stop{Kind: "condition_changed"}
	}
	names := map[string]bool{}
	for _, name := range served {
		names[name] = true
	}
	for _, prompt := range prompts {
		set := append(append([]string{}, prompt.Acceptable...), prompt.Forbidden...)
		slices.Sort(set)
		for _, name := range set {
			if !names[name] {
				return Stop{Kind: "prompt_tool_absent", Prompt: prompt.Name, Tool: name}
			}
		}
	}
	for _, prompt := range prompts {
		acceptable := map[string]bool{}
		for _, name := range prompt.Acceptable {
			acceptable[name] = true
		}
		all := true
		for _, name := range served {
			if !acceptable[name] {
				all = false
				break
			}
		}
		if all {
			return Stop{Kind: "prompt_vacuous", Prompt: prompt.Name}
		}
	}
	return Stop{}
}
