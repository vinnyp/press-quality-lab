//go:build scripted

// record-plan-inputs exposes the independent case oracle to the manual recorder.
package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/vinnyp/press-quality-lab/internal/caseassembly"
)

func run() error {
	root := "."
	if len(os.Args) == 2 {
		root = os.Args[1]
	}
	var routes struct {
		Cases []struct {
			ID    string `json:"id"`
			Route string `json:"route"`
		} `json:"cases"`
	}
	if err := caseassembly.Read(filepath.Join(root, "testdata/offline-case-match.json"), &routes); err != nil {
		return err
	}
	rows := []any{}
	kit := filepath.Join(root, "docs/specs/conformance-collection-1.5")
	for _, route := range routes.Cases {
		if route.Route != "real" {
			continue
		}
		dir := filepath.Join(kit, "cases", route.ID)
		var c caseassembly.Case
		if err := caseassembly.Read(filepath.Join(dir, "case.json"), &c); err != nil {
			return err
		}
		var subject, input, preimages, behaviour, baseline map[string]any
		calls := []any{}
		if c.Kind == "judge-checked" {
			for name, target := range map[string]*map[string]any{c.Input.SubjectFile: &subject, "input.json": &input, "preimages.json": &preimages} {
				if err := caseassembly.Read(filepath.Join(dir, name), target); err != nil {
					return err
				}
			}
			data, err := os.ReadFile(filepath.Join(dir, c.Input.SubjectFile))
			if err != nil {
				return err
			}
			data, err = caseassembly.CompleteOfflineSubject(c, data)
			if err != nil {
				return err
			}
			if err := json.Unmarshal(data, &subject); err != nil {
				return err
			}
			if err := caseassembly.Read(filepath.Join(kit, "behaviour", c.Input.Form+".json"), &behaviour); err != nil {
				return err
			}
			if c.Input.Baseline != nil {
				if err := caseassembly.Read(filepath.Join(dir, *c.Input.Baseline), &baseline); err != nil {
					return err
				}
			}
			calls, err = caseassembly.OfflineStartedCalls(c, subject, input, preimages, behaviour, baseline)
			if err != nil {
				return fmt.Errorf("%s: %w", c.ID, err)
			}
		}
		rows = append(rows, map[string]any{"id": c.ID, "form": c.Input.Form, "calls": calls, "subject": subject})
	}
	return json.NewEncoder(os.Stdout).Encode(rows)
}

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
