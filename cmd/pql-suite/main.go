package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/spf13/cobra"
)

const checksOnlyExit = 3
const runnerRole = "pql-suite"

func command(stdout, stderr io.Writer) *cobra.Command {
	root := &cobra.Command{Use: runnerRole, SilenceUsage: true, SilenceErrors: true}
	root.SetOut(stdout)
	root.SetErr(stderr)
	var scale int
	var out string
	run := &cobra.Command{Use: "run", Args: cobra.NoArgs, RunE: func(cmd *cobra.Command, _ []string) error {
		dir, err := os.Getwd()
		if err != nil {
			return err
		}
		for {
			if _, err := os.Stat(filepath.Join(dir, "go.mod")); err == nil {
				break
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				return fmt.Errorf("module root not found")
			}
			dir = parent
		}
		if out == "" {
			return fmt.Errorf("out directory is required")
		}
		result, err := preflight(dir, scale, os.Environ(), defaultDependencies())
		if err != nil {
			return err
		}
		for _, c := range result.Checks {
			if !c.Passed {
				return fmt.Errorf("%s: %s; every result not_evaluated", c.Name, c.Problem)
			}
		}
		return errChecksOnly
	}}
	run.Flags().IntVar(&scale, "scale", 0, "manifest budget scale")
	run.Flags().StringVar(&out, "out", "", "evidence output directory")
	root.AddCommand(run)
	return root
}

var errChecksOnly = fmt.Errorf("checks passed; this version runs no tests yet")

func execute(args []string, stdout, stderr io.Writer) int {
	cmd := command(stdout, stderr)
	cmd.SetArgs(args)
	if err := cmd.Execute(); err != nil {
		if _, writeErr := fmt.Fprintln(stderr, err); writeErr != nil {
			return 1
		}
		if err == errChecksOnly {
			return checksOnlyExit
		}
		return 1
	}
	return 0
}
func main() { os.Exit(execute(os.Args[1:], os.Stdout, os.Stderr)) }
