package unconfined

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRound3StartFailureBudget(t *testing.T) {
	w := workspace(t)
	source := filepath.Join(t.TempDir(), "not-executable-format")
	if err := os.WriteFile(source, []byte("synthetic invalid executable\n"), 0700); err != nil {
		t.Fatal(err)
	}
	c, err := w.StageLive(source, true, filepath.Dir(source))
	if err != nil {
		t.Fatal(err)
	}
	home, err := w.LiveHome("")
	if err != nil {
		t.Fatal(err)
	}
	s := Source{Workspace: w}
	got, err := s.Observe(Invocation{Copy: c, Settings: Settings{Home: home}, Budget: Budget{Duration: time.Second}})
	if err != nil || !got.CouldNotStart || got.Timing.Budget != time.Second {
		t.Fatalf("got %+v err %v", got, err)
	}
}
