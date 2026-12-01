package grade

import (
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func TestMain(m *testing.M) {
	if fixture := os.Getenv("PQL_SIGNAL_FIXTURE"); fixture != "" {
		actual, actualErr := os.Stat(os.TempDir())
		expected, expectedErr := os.Stat(filepath.Dir(fixture))
		if os.Getenv("TMPDIR") == "" || os.Getenv("GOTMPDIR") != "" || actualErr != nil || expectedErr != nil || !os.SameFile(actual, expected) {
			fmt.Fprintln(os.Stderr, "test TMPDIR isolation failed")
			os.Exit(1)
		}
		os.Exit(m.Run())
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
		return m.Run()
	}()
	if err := os.RemoveAll(isolated); err != nil {
		fmt.Fprintln(os.Stderr, err)
		code = 1
	}
	os.Exit(code)
}
