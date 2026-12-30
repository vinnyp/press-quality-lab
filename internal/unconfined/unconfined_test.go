package unconfined

import (
	"os"
	"strconv"
	"strings"
	"testing"
)

// QH13: portable offline process boundary.
func TestStartSession(t *testing.T) {
	out, err := os.CreateTemp(t.TempDir(), "session")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := out.Close(); err != nil {
			t.Error(err)
		}
	}()
	// ps reports the shell's process group, which a new session sets to its pid.
	p, err := (Launcher{}).Start("/bin/sh", []string{"sh", "-c", "ps -o pgid= -p $$; exit 0"}, []string{"PATH=/bin:/usr/bin"}, []*os.File{nil, out, out})
	if err != nil {
		t.Fatal(err)
	}
	state, err := p.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if !state.Success() {
		t.Fatal(state)
	}
	data, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	group, err := strconv.Atoi(strings.TrimSpace(string(data)))
	if err != nil || group != p.Pid {
		t.Fatalf("group %q, pid %d: %v", data, p.Pid, err)
	}
}
