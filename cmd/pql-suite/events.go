package main

import (
	"bufio"
	"encoding/json"
	"io"
	"strings"
)

type testEvent struct {
	Action string
	Test   string
	Output string
}

// readRun consumes test2json events, never retaining unstructured output.
func readRun(r io.Reader, name string, output func(string) error) (string, error) {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 4096), 1<<20)
	ran, passed, skipped, failed := false, false, false, false
	for scanner.Scan() {
		var event testEvent
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return "failed", nil
		}
		relevant := event.Test == name || strings.HasPrefix(event.Test, name+"/")
		if event.Test == name && event.Action == "run" {
			ran = true
		}
		if event.Test == name && event.Action == "pass" {
			if passed {
				failed = true
			}
			passed = true
		}
		if relevant && event.Action == "skip" {
			skipped = true
		}
		if event.Action == "pass" && event.Test != "" && !relevant {
			failed = true
		}
		if event.Action == "fail" {
			failed = true
		}
		if relevant && event.Action == "output" && output != nil {
			if err := output(event.Output); err != nil {
				return "not_evaluated", err
			}
		}
	}
	if err := scanner.Err(); err != nil {
		return "failed", nil
	}
	if skipped || !ran {
		return "not_evaluated", nil
	}
	if passed && !failed {
		return "passed", nil
	}
	return "failed", nil
}

func summarizeRuns(id string, runs []string) testResult {
	result := testResult{ID: id, Result: "failed"}
	for _, run := range runs {
		if run == "passed" {
			result.PassingRuns++
		}
		if run == "not_evaluated" {
			result.Result = "not_evaluated"
		}
	}
	if len(runs) > 0 && result.PassingRuns == len(runs) {
		result.Result = "passed"
	}
	return result
}
