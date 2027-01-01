// record-plan-inputs exposes the independent case oracle to the manual recorder.
package main

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

func writeInputs(root string, output io.Writer) error {
	rows := []any{}
	kit := filepath.Join(root, "docs/specs/conformance")
	entries, err := os.ReadDir(filepath.Join(kit, "cases"))
	if err != nil {
		return err
	}
	exceptions := map[string]string{}
	if err := Read(filepath.Join(root, "testdata/offline-case-match.json"), &exceptions); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, entry := range entries {
		if !entry.IsDir() {
			return fmt.Errorf("case entry is not a directory: %s", entry.Name())
		}
		dir := filepath.Join(kit, "cases", entry.Name())
		var c Case
		if err := Read(filepath.Join(dir, "case.json"), &c); err != nil {
			return err
		}
		if c.ID != entry.Name() {
			return fmt.Errorf("case directory %s has id %s", entry.Name(), c.ID)
		}
		if c.Input.Mode != "offline" {
			continue
		}
		seen[c.ID] = true
		if reason, excluded := exceptions[c.ID]; excluded {
			if strings.TrimSpace(reason) == "" {
				return fmt.Errorf("exception %s has no reason", c.ID)
			}
			continue
		}
		var subject, input, preimages, behaviour, baseline map[string]any
		calls := []any{}
		if c.Kind == "judge-checked" {
			for name, target := range map[string]*map[string]any{c.Input.SubjectFile: &subject, "input.json": &input, "preimages.json": &preimages} {
				if err := Read(filepath.Join(dir, name), target); err != nil {
					return err
				}
			}
			if err := Read(filepath.Join(kit, "recordings", c.Input.Form+".json"), &behaviour); err != nil {
				return err
			}
			if c.Input.Baseline != nil {
				if err := Read(filepath.Join(dir, *c.Input.Baseline), &baseline); err != nil {
					return err
				}
			}
			calls, err = OfflineStartedCalls(c, subject, input, preimages, behaviour, baseline)
			if err != nil {
				return fmt.Errorf("%s: %w", c.ID, err)
			}
		}
		rows = append(rows, map[string]any{"id": c.ID, "form": c.Input.Form, "calls": calls, "subject": subject})
	}
	for id := range exceptions {
		if !seen[id] {
			return fmt.Errorf("exception %s has no offline case", id)
		}
	}
	return json.NewEncoder(output).Encode(rows)
}

func main() {
	root := "."
	if len(os.Args) == 2 {
		root = os.Args[1]
	}
	if err := writeInputs(root, os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
