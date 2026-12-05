package store

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestRemovalAtDoesNotSweep(t *testing.T) {
	// QL25: dry-run opens without New's approval sweep and creates no store.
	s := u10Store(t)
	nonce := u10Issue(t, s, time.Now().Add(-48*time.Hour), nil)
	pending := filepath.Join(s.root, "approvals", nonceName(nonce)+".pending")
	if _, err := os.Stat(pending); err != nil {
		t.Fatal(err)
	}
	paths, err := RemoveRecordingAt(s.root, Removal{Digest: strings.Repeat("a", 64), DryRun: true})
	if err != nil || len(paths) != 0 {
		t.Fatal(paths, err)
	}
	if _, err = os.Stat(pending); err != nil {
		t.Fatal("dry-run swept approval", err)
	}
	missing := filepath.Join(t.TempDir(), "missing")
	if _, err = RemoveRecordingAt(missing, Removal{Digest: strings.Repeat("a", 64), DryRun: true}); err != nil {
		t.Fatal(err)
	}
	if _, err = os.Stat(missing); !os.IsNotExist(err) {
		t.Fatal("created absent store", err)
	}
}
