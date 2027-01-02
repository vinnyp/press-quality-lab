package main

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
)

// QL2: a version 1.5 file without live is refused before the relay launcher check.
func TestMissingLiveDoesNotStartRelayProcess(t *testing.T) {
	path := frontBinary(t, "", false)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	dir := t.TempDir()
	// Leave the companion absent: reaching the real launcher's CheckRelay
	// produces relay_unusable. This tests preflight ordering, not a start.
	if err := os.Mkdir(filepath.Join(dir, "bin"), 0700); err != nil {
		t.Fatal(err)
	}
	if err := testexecfile.WriteFile(filepath.Join(dir, "bin", "subject"), []byte("#!/bin/sh\nprintf synthetic\n"), 0700); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "subject.json")
	if err := os.WriteFile(file, []byte(pipelineSubject), 0600); err != nil {
		t.Fatal(err)
	}
	code, _, diagnostic := frontProcess(t, path, "grade", file, "--mode", "live", "--json")
	if bytes.Contains(diagnostic, []byte(`"cause":"relay_unusable"`)) {
		t.Fatal("launcher check reached before missing-live refusal: cause=relay_unusable")
	}
	if code != 2 || !bytes.Contains(diagnostic, []byte(`"cause":"live_declarations_missing","rule":"QL9"`)) {
		t.Fatalf("missing-live refusal: %d %s", code, diagnostic)
	}
}
