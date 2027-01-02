package main

import (
	"encoding/json"
	"fmt"
	"io"
	"regexp"
	"strings"
)

// Each slash-separated component is a separate regular expression to go test.
func testPattern(name string) string {
	parts := strings.Split(name, "/")
	for i, part := range parts {
		parts[i] = "^" + regexp.QuoteMeta(part) + "$"
	}
	return strings.Join(parts, "/")
}

type testEvent struct {
	Action, Package, Test, Output, OutputType string
}

type observation struct {
	Started, Ended, Passed, Failed bool
	Skipped, Panic                 bool
	Output, Assertion              string
	SkippedParent, ParentOutput    string
}

// Keep parent and child output separate. Exit status cannot identify the test
// which noticed a fault, and an ordinary log line is not an assertion.
func observe(reader io.Reader, pkg, name string) (observation, error) {
	var result observation
	decoder := json.NewDecoder(reader)
	parentOutput := map[string]string{}
	for {
		var event testEvent
		if err := decoder.Decode(&event); err != nil {
			if err == io.EOF {
				return result, nil
			}
			return result, fmt.Errorf("test events: %w", err)
		}
		if event.Package != pkg {
			continue
		}
		if event.Test != "" && strings.HasPrefix(name, event.Test+"/") {
			parentOutput[event.Test] += event.Output
			if event.Action == "skip" {
				result.SkippedParent = event.Test
				result.ParentOutput = strings.TrimSpace(parentOutput[event.Test])
			}
		}
		related := event.Test == name || strings.HasPrefix(event.Test, name+"/")
		if event.Action == "skip" && related {
			result.Skipped = true
		}
		assertion := event.OutputType == "error" || event.OutputType == "error-continue"
		if strings.Contains(event.Output, "panic:") && !assertion {
			result.Panic = true
		}
		if related {
			result.Output += event.Output
		}
		if event.Test != name {
			continue
		}
		if assertion {
			for _, line := range strings.SplitAfter(event.Output, "\n") {
				if !strings.HasPrefix(strings.TrimSpace(line), "want") {
					result.Assertion += line
				}
			}
		}
		switch event.Action {
		case "run":
			result.Started = true
		case "pass":
			result.Ended, result.Passed = true, true
		case "skip":
			result.Ended = true
		case "fail":
			result.Ended, result.Failed = true, true
		}
	}
}
