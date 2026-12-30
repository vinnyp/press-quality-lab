package unconfined

import (
	"fmt"
	"os"
	"testing"
	"time"
)

// QH25: resolving a used, unsearchable home must not launch a process or end
// the grade. This tests the launcher boundary independently of snapshot resets.
func TestUsedHomePermissionProof(t *testing.T) {
	if os.Geteuid() == 0 {
		t.Fatal("home permission proof requires a non-root user; root defeats the locks")
	}
	for _, mode := range []os.FileMode{0000, 0400, 0600, 0100} {
		t.Run(fmt.Sprintf("%03o", mode), func(t *testing.T) {
			w := workspace(t)
			home, err := w.LiveHome("")
			if err != nil {
				t.Fatal(err)
			}
			if err := os.Chmod(home, mode); err != nil {
				t.Fatal(err)
			}
			t.Cleanup(func() {
				if err := os.Chmod(home, 0700); err != nil && !os.IsNotExist(err) {
					t.Error(err)
				}
			})
			s := Source{Workspace: w}
			got, err := s.Observe(Invocation{SystemExecutable: "/bin/sh", Args: []string{"-c", "printf should-not-start"}, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}})
			if err != nil || !got.HomeUnavailable || got.PID != 0 || !got.Started.IsZero() || len(got.Stdout) != 0 {
				t.Fatalf("unavailable home: %+v error=%v", got, err)
			}
		})
	}
}
