package grade

import (
	"bytes"
	"errors"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"strings"
	"testing"
)

// QE20 with QE14: cleanup changes the process exit only, preserves the stored
// judge code, and names the directory on stderr before the CLI report.
func TestU7CleanupKeepsJudgeCode(t *testing.T) {
	o, d, saved := fixture(t)
	o.JSON = true
	var out, diagnostic bytes.Buffer
	d.Stderr = &diagnostic
	d.Remove = func(*throwaway.Workspace) error { return errors.New("synthetic removal failure") }
	code, err := Run(o, d, &out)
	if code != 70 || err == nil || saved.ExitCode != 4 {
		t.Fatalf("cleanup result: code=%d error=%v saved=%d", code, err, saved.ExitCode)
	}
	lines := strings.Split(strings.TrimSuffix(diagnostic.String(), "\n"), "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "cleanup failed; directory left behind: ") {
		t.Fatalf("stderr %q", diagnostic.String())
	}
}
