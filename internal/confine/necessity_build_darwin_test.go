//go:build darwin && necessity_test

package confine

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/formtest/suitebuild"
)

func necessityBuild(t *testing.T, probe bool) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	binary := filepath.Join(dir, "pql")
	tags := ""
	if probe {
		tags = "necessity_test"
	}
	suitebuild.Build(t, "cmd/pql", tags, binary)
	return binary
}

func TestNecessityProbeBuild(t *testing.T) {
	// Compile smoke: the clean native probe compiles without cgo. It is never
	// executed by this test; execution belongs to the macos_evidence suite.
	binary := necessityBuild(t, true)
	b, err := os.ReadFile(binary)
	if err != nil {
		t.Fatal(err)
	}

	if !bytes.Contains(b, []byte("internal/confine.u16Allowance")) {
		t.Fatal("necessity probe did not reach the built binary")
	}
}

func TestNecessityAllowanceDispatch(t *testing.T) {
	// KTD14: the hidden dispatcher preserves the probe's fourth path argument.
	// This native clean probe is unconfined; it runs no macOS evidence scenario.
	binary := necessityBuild(t, true)
	dir := t.TempDir()
	path := filepath.Join(dir, "value")
	if err := os.WriteFile(path, []byte("A"), 0600); err != nil {
		t.Fatal(err)
	}
	output := filepath.Join(dir, "output")
	out, err := os.Create(output)
	if err != nil {
		t.Fatal(err)
	}
	child, startErr := os.StartProcess(binary, []string{binary, SelfTestMode, "u16_allowance", "read", path}, &os.ProcAttr{Env: []string{}, Files: []*os.File{nil, out, out}})
	if startErr != nil {
		if err := out.Close(); err != nil {
			t.Error(err)
		}
		t.Fatal(startErr)
	}
	state, waitErr := child.Wait()
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile(output)
	if err != nil {
		t.Fatal(err)
	}
	if waitErr != nil || !state.Success() || string(b) != "attempt_read\nreturned n=1 byte=65 error=<nil>\n" {
		t.Fatalf("state=%v wait=%v output=%q", state, waitErr, b)
	}
}
