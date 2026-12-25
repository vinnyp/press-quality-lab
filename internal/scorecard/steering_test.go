package scorecard

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestSteeringGoldenCases(t *testing.T) {
	for _, name := range []string{"case-011", "case-012", "case-013"} {
		t.Run(name, func(t *testing.T) {
			raw, err := os.ReadFile(filepath.Join("../../"+kitpath.Steering+"/cases", name, "case.json"))
			if err != nil {
				t.Fatal(err)
			}
			v, ok := strictjson.Read(raw, strictjson.Bounds{Bytes: 16 << 20, Depth: 64, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("case parse")
			}
			for i, step := range arr(obj(v)["steps"]) {
				expect := obj(obj(step)["expect"])
				member := obj(expect["record_steering"])
				if member == nil {
					continue
				}
				lines, err := SteeringLines(SteeringLinesInput{Record: member})
				if err != nil {
					t.Fatal(err)
				}
				want := []string{}
				for _, line := range arr(expect["scorecard"]) {
					s, ok := line.(string)
					if !ok {
						t.Fatal("scorecard line is not a string")
					}
					want = append(want, s)
				}
				if !reflect.DeepEqual(lines, want) {
					t.Fatalf("step %d lines\ngot %q\nwant %q", i+1, lines, want)
				}
			}
		})
	}
}

func TestSteeringLineOrder(t *testing.T) {
	pool := object{"condition": "earlier", "sequence": strictjson.Number("1"), "counts": object{}, "judged": false}
	input := SteeringLinesInput{Record: object{"disclosures": array{"acceptable_not_forwarded", "claude_code_other", "p0_until_renamed", "writers_live", "data_to_model", "cost_estimate", "sampling_unknown"}, "prompts": array{object{"name": "find", "earlier": array{pool}}}, "launch_failures": array{object{"row": "launch_subject"}}, "stop": object{"kind": "cap_reached"}}, Recovered: []int{9, 2}, Deleted: []int{10, 2}}
	lines, err := SteeringLines(input)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{
		"Claude Code reports no sampling settings, so every trial records sampling as unknown, and a steering baseline compares results whose sampling was unknown on both sides.",
		"Dollar figures are estimates at the public API's prices. Under a Claude subscription the trials are charged to the subscription's usage limits instead.",
		"Tool results from the live account, including other people's data, are sent to Claude's model service under your subscription's terms, and the trial store keeps them until you delete them with pql steering delete-transcripts.",
		"Trials may run tools that change the live account, and tool results can carry text from other people that steers the agent toward those tools. The judge treats every trial as independent; these trials may not be.",
		"An errored trial spends the prompt's error budget, so this prompt stays not measured until its name or its condition changes.",
		"This prompt's pool was measured under other Claude Code versions than the one this run would use. A full pool is not measured again while its condition is unchanged.",
		"None of this prompt's acceptable tools is forwarded, so every acceptable call is refused, and the agent's later calls also show how it reacts to the refusal.",
		`{"earlier":[{"condition":"earlier","counts":{},"judged":false,"sequence":1}],"name":"find"}`,
		"launch_subject", "2 recovered", "9 recovered", "2/transcript.deleted.json deleted", "10/transcript.deleted.json deleted",
		`{"condition":"earlier","counts":{},"judged":false,"sequence":1} not judged`, "cap_reached",
	}
	if !reflect.DeepEqual(lines, want) {
		t.Fatalf("lines\ngot %q\nwant %q", lines, want)
	}
}
