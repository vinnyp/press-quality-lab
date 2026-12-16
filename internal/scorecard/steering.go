package scorecard

import (
	"slices"
	"strconv"

	"github.com/vinnyp/press-quality-lab/internal/jcs"
)

// SteeringLinesInput contains record facts and the store's recovery and deletion
// launch counters. Unrequired contains pools of prompts no longer required;
// these are always displayed as not judged. No store is read here.
type SteeringLinesInput struct {
	Record             object
	Recovered, Deleted []int
	Unrequired         array
}

var steeringDisclosures = []struct{ code, text string }{
	{"sampling_unknown", "Claude Code reports no sampling settings, so every trial records sampling as unknown, and a steering baseline compares results whose sampling was unknown on both sides."},
	{"cost_estimate", "Dollar figures are estimates at the public API's prices. Under a Claude subscription the trials are charged to the subscription's usage limits instead."},
	{"data_to_model", "Tool results from the live account, including other people's data, are sent to Claude's model service under your subscription's terms, and the trial store keeps them until you delete them with pql steering delete-transcripts."},
	{"writers_live", "Trials may run tools that change the live account, and tool results can carry text from other people that steers the agent toward those tools. The judge treats every trial as independent; these trials may not be."},
	{"p0_until_renamed", "An errored trial spends the prompt's error budget, so this prompt stays not measured until its name or its condition changes."},
	{"claude_code_other", "This prompt's pool was measured under other Claude Code versions than the one this run would use. A full pool is not measured again while its condition is unchanged."},
	{"acceptable_not_forwarded", "None of this prompt's acceptable tools is forwarded, so every acceptable call is refused, and the agent's later calls also show how it reacts to the refusal."},
}

// SteeringLines returns LS36's lines verbatim; terminal escaping belongs to the
// caller's printer. The caller invokes it only for a steering scope.
func SteeringLines(in SteeringLinesInput) ([]string, error) {
	lines := []string{}
	for _, disclosure := range steeringDisclosures {
		if slices.Contains(arr(in.Record["disclosures"]), any(disclosure.code)) {
			lines = append(lines, disclosure.text)
		}
	}
	appendJSON := func(v any, suffix string) error {
		raw, err := jcs.Canonical(v)
		if err == nil {
			lines = append(lines, string(raw)+suffix)
		}
		return err
	}
	earlier := array{}
	for _, prompt := range arr(in.Record["prompts"]) {
		if err := appendJSON(prompt, ""); err != nil {
			return nil, err
		}
		for _, pool := range arr(obj(prompt)["earlier"]) {
			if obj(pool)["judged"] == false {
				earlier = append(earlier, pool)
			}
		}
	}
	for _, failure := range arr(in.Record["launch_failures"]) {
		lines = append(lines, text(obj(failure)["row"]))
	}
	for _, group := range []struct {
		values []int
		suffix string
	}{{in.Recovered, " recovered"}, {in.Deleted, "/transcript.deleted.json deleted"}} {
		values := append([]int(nil), group.values...)
		slices.Sort(values)
		for _, launch := range values {
			lines = append(lines, strconv.Itoa(launch)+group.suffix)
		}
	}
	earlier = append(earlier, in.Unrequired...)
	for _, pool := range earlier {
		if err := appendJSON(pool, " not judged"); err != nil {
			return nil, err
		}
	}
	if stop := obj(in.Record["stop"]); stop["kind"] != nil {
		lines = append(lines, text(stop["kind"]))
	}
	return lines, nil
}
