package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/testexecfile"
)

// QL2: a version 1.5 file with no live section is refused before a relay starts.
func TestMissingLiveDoesNotStartRelayProcess(t *testing.T) {
	path := frontBinary(t, "", false)
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("XDG_STATE_HOME", filepath.Join(home, "state"))
	t.Setenv("XDG_DATA_HOME", filepath.Join(home, "data"))
	dir := t.TempDir()
	marker := filepath.Join(dir, "relay-started")
	relay := filepath.Join(filepath.Dir(path), "pql-relay")
	quote := "'" + strings.ReplaceAll(marker, "'", "'\\''") + "'"
	if err := testexecfile.WriteFile(relay, []byte("#!/bin/sh\nprintf started > "+quote+"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	// A positive control proves that starting the installed companion leaves the witness.
	if output, err := exec.Command(relay).CombinedOutput(); err != nil {
		t.Fatalf("relay control: %v %s", err, output)
	}
	if data, err := os.ReadFile(marker); err != nil || string(data) != "started" {
		t.Fatalf("relay control witness: %q %v", data, err)
	}
	if err := os.Remove(marker); err != nil {
		t.Fatal(err)
	}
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
	if code != 2 || !bytes.Contains(diagnostic, []byte(`"cause":"live_declarations_missing","rule":"QL9"`)) {
		t.Fatalf("missing-live refusal: %d %s", code, diagnostic)
	}
	data, err := os.ReadFile(marker)
	if err == nil {
		t.Fatalf("relay started before missing-live refusal: %q", data)
	}
	if !os.IsNotExist(err) {
		t.Fatal(err)
	}
}
