package observe

import (
	"bytes"
	"regexp"
)

var (
	crashGoStack     = regexp.MustCompile(`^goroutine [0-9]+ .*\]:$`)
	crashRust        = regexp.MustCompile(`^thread '.*'( panicked at | \([0-9]+\) panicked at )`)
	crashNodeVersion = regexp.MustCompile(`^Node\.js v[0-9]+\.[0-9]+\.[0-9]+$`)
)

// ProbeCrash reads QP19's closed signature list and QO5's signal attribution.
// A cut stream is searched only in its kept bytes; absence of a match does not
// establish that dropped bytes held no crash. Callers handle that uncertainty.
func ProbeCrash(r Run) (bool, string, error) {
	attribution, err := OfflineAttribute(r)
	if err != nil {
		return false, "", err
	}
	if attribution == Crashed {
		return true, "signal", nil
	}
	if attribution != Exited || r.End.Code == 0 {
		return false, "", nil
	}
	lines := bytes.Split(r.Stderr, []byte{'\n'})
	var goReport, goStack, nodeVersion, nodeStack bool
	for i, line := range lines {
		if i < len(lines)-1 {
			line = bytes.TrimSuffix(line, []byte{'\r'})
		}
		goReport = goReport || bytes.HasPrefix(line, []byte("panic: ")) || bytes.HasPrefix(line, []byte("fatal error: "))
		goStack = goStack || crashGoStack.Match(line)
		if crashRust.Match(line) {
			return true, "rust", nil
		}
		if bytes.Equal(line, []byte("Traceback (most recent call last):")) && i+1 < len(lines) && bytes.HasPrefix(lines[i+1], []byte("  File \"")) {
			return true, "python", nil
		}
		nodeVersion = nodeVersion || crashNodeVersion.Match(line)
		nodeStack = nodeStack || bytes.HasPrefix(line, []byte("    at "))
	}
	if goReport && goStack {
		return true, "go", nil
	}
	if nodeVersion && nodeStack {
		return true, "node", nil
	}
	return false, "", nil
}
