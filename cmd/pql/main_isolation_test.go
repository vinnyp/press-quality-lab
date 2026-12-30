package main

import (
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	// The killed journal helper uses only its parent's temporary directory.
	if os.Getenv("PQL_TRIAL_KILL_HELPER") == "1" {
		os.Exit(m.Run())
	}
	if len(os.Args) == 2 && os.Args[1] == "__pql_live_fast" {
		os.Exit(0)
	}
	if len(os.Environ()) == 0 && len(os.Args) == 1 {
		liveFaultRelayHelper()
		os.Exit(0)
	}
	if err := suitebuild.CheckScale(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	original := os.TempDir()
	isolated, err := os.MkdirTemp(original, "pql-test-tmp-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	code := func() int {
		if err := os.Setenv("TMPDIR", isolated); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		if os.TempDir() != isolated || os.TempDir() == original {
			fmt.Fprintln(os.Stderr, "test TMPDIR isolation failed")
			return 1
		}
		packageBuildRoot = filepath.Join(isolated, "package-builds")
		if err := os.Mkdir(packageBuildRoot, 0700); err != nil {
			fmt.Fprintln(os.Stderr, err)
			return 1
		}
		return m.Run()
	}()
	if err := os.RemoveAll(isolated); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
