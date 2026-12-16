//go:build scripted

package main

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringClockTombstone(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	applicationRoot, err := store.ApplicationSupportRoot()
	if err != nil {
		t.Fatal(err)
	}
	if err = os.MkdirAll(applicationRoot, 0700); err != nil {
		t.Fatal(err)
	}
	subject := filepath.Join(t.TempDir(), "subject.json")
	if err := os.WriteFile(subject, []byte(`{}`), 0600); err != nil {
		t.Fatal(err)
	}
	subject, err = filepath.EvalSymlinks(subject)
	if err != nil {
		t.Fatal(err)
	}
	root := filepath.Join(t.TempDir(), "trials")
	trials, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err = trials.WriteLaunch(subject, store.LaunchRecord{Launch: 1, SubjectFile: subject, Status: "launched"}); err != nil {
		t.Fatal(err)
	}
	if _, err = trials.WriteTranscript(subject, 1, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`null`)}}); err != nil {
		t.Fatal(err)
	}
	if err = trials.WriteObservation(subject, store.ObservationRecord{Launch: 1, Ended: "2026-12-12T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	var out, diagnostic bytes.Buffer
	code := run([]string{"steering", "delete-transcripts", subject, "--trial-store", root, "--seam", "clock=2026-12-13T00:00:00Z"}, strings.NewReader(""), &out, &diagnostic)
	if code != 0 {
		t.Fatalf("delete exit=%d: %s", code, diagnostic.String())
	}
	dir := filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))), "1")
	raw, err := os.ReadFile(filepath.Join(dir, "transcript.deleted.json"))
	if err != nil {
		t.Fatal(err)
	}
	var tombstone struct{ Deleted string }
	if err = json.Unmarshal(raw, &tombstone); err != nil {
		t.Fatal(err)
	}
	if tombstone.Deleted != "2026-12-13T00:00:00Z" {
		t.Fatalf("tombstone deleted=%s, want 2026-12-13T00:00:00Z", tombstone.Deleted)
	}
	if _, err = os.Stat(filepath.Join(dir, "transcript.jsonl")); !os.IsNotExist(err) {
		t.Fatalf("transcript remains: %v", err)
	}
}
