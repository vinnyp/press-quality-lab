package unconfined

import (
	"fmt"
	"testing"
)

// QE10: retain the process-pipe boundary and full-drain checks from the former
// confinement runner. Capturing only the retained head must not block the child
// or lose the count of bytes beyond that head, on either stream.
func TestOfflineCaptureDrain(t *testing.T) {
	for _, size := range []int{0, 1 << 20, (1 << 20) + 1, 3 << 20} {
		t.Run(fmt.Sprint(size), func(t *testing.T) {
			s, inv := offlineInvocation(t)
			inv.Settings.Offline = true
			inv.ImmediateKill = true
			inv.Args = []string{"-c", fmt.Sprintf("head -c %d /dev/zero; head -c %d /dev/zero >&2", size, size)}
			if size == 0 {
				inv.Args = []string{"-c", ":"}
			}
			run, err := s.Observe(inv)
			if err != nil || run.CouldNotStart || run.ExitCode != 0 || run.EngineKilled || run.OutputCutAfterExit {
				t.Fatalf("process did not finish: %+v: %v", run, err)
			}
			if len(run.Stdout) != min(size, 1<<20) || len(run.Stderr) != min(size, 1<<20) || run.StdoutSeen != int64(size) || run.StderrSeen != int64(size) || run.StdoutCut != (size > 1<<20) || run.StderrCut != (size > 1<<20) {
				t.Fatalf("size=%d stdout=%d/%d cut=%t stderr=%d/%d cut=%t", size, len(run.Stdout), run.StdoutSeen, run.StdoutCut, len(run.Stderr), run.StderrSeen, run.StderrCut)
			}
		})
	}
}
