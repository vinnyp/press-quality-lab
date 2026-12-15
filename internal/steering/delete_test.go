package steering_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/store"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestDeleteTranscripts(t *testing.T) {
	const subject = "/synthetic/subject.json"
	root := filepath.Join(t.TempDir(), "trials")
	s, err := store.NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	pathDir := func(subject string) string {
		return filepath.Join(root, fmt.Sprintf("%x", sha256.Sum256([]byte(subject))))
	}
	launchDir := func(subject string, n uint64) string { return filepath.Join(pathDir(subject), fmt.Sprint(n)) }
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	ended := now.Add(-time.Hour).Format(time.RFC3339)
	for _, n := range []uint64{10, 2, 1, 3} {
		if err := s.WriteLaunch(subject, store.LaunchRecord{Launch: n}); err != nil {
			t.Fatal(err)
		}
		ref, err := s.WriteTranscript(subject, n, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`{"text":"synthetic output"}`)}})
		if err != nil {
			t.Fatal(err)
		}
		if n == 3 {
			continue
		} // An uncommitted partial transcript is kept.
		observation := store.ObservationRecord{Launch: n, Ended: ended, Transcript: &ref}
		if n == 2 {
			observation.Transcript = nil
			observation.Recovered = true
		}
		if n == 10 {
			observation.Ended = now.Format(time.RFC3339)
		}
		if err := s.WriteObservation(subject, observation); err != nil {
			t.Fatal(err)
		}
	}
	pools := store.PoolSequence{Next: 2, Pools: []store.PoolEntry{{CheckID: "check", Condition: "condition", Sequence: 1}}}
	if err := s.WritePools(subject, pools); err != nil {
		t.Fatal(err)
	}
	preserved := map[string][]byte{}
	for _, path := range []string{filepath.Join(pathDir(subject), "pools.json"), filepath.Join(launchDir(subject, 1), "observation.json"), filepath.Join(launchDir(subject, 2), "observation.json"), filepath.Join(launchDir(subject, 1), "launch.json")} {
		data, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		preserved[path] = data
	}
	dry, err := s.DeleteTranscripts(subject, &now, now, true)
	if err != nil {
		t.Fatal(err)
	}
	if len(dry.Transcripts) != 2 || dry.Transcripts[0].Launch != 1 || dry.Transcripts[1].Launch != 2 {
		t.Fatalf("dry list: %+v", dry)
	}
	const expectedDigest = "e65c5b0ebbc7b9943ba3a956fed04d5b88561af1fb699149fc67c19207ba7e4c"
	for _, entry := range dry.Transcripts {
		if entry.SHA256 != expectedDigest {
			t.Fatalf("deletion digest: %s, want %s", entry.SHA256, expectedDigest)
		}
	}
	for _, n := range []uint64{1, 2} {
		if _, err := os.Stat(filepath.Join(launchDir(subject, n), "transcript.jsonl")); err != nil {
			t.Fatal(err)
		}
		if _, err := s.ReadTombstone(subject, n); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("dry run wrote tombstone: %v", err)
		}
	}
	deleted, err := s.DeleteTranscripts(subject, &now, now, false)
	if err != nil {
		t.Fatal(err)
	}
	if deleted.DryRun || !reflect.DeepEqual(dry.Transcripts, deleted.Transcripts) {
		t.Fatalf("deleted list: %+v", deleted)
	}
	for _, entry := range deleted.Transcripts {
		tombstone, err := s.ReadTombstone(subject, entry.Launch)
		if err != nil {
			t.Fatal(err)
		}
		if tombstone.SHA256 != entry.SHA256 || tombstone.Deleted != now.Format(time.RFC3339) {
			t.Fatalf("tombstone: %+v", tombstone)
		}
		if _, err := os.Stat(filepath.Join(launchDir(subject, entry.Launch), "transcript.jsonl")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("transcript survived: %v", err)
		}
	}
	for _, n := range []uint64{3, 10} {
		if _, err := os.Stat(filepath.Join(launchDir(subject, n), "transcript.jsonl")); err != nil {
			t.Fatal(err)
		}
	}
	for path, want := range preserved {
		got, err := os.ReadFile(path)
		if err != nil || !bytes.Equal(got, want) {
			t.Fatalf("deletion changed durable evidence: %s", filepath.Base(path))
		}
	}
	again, err := s.DeleteTranscripts(subject, &now, now, false)
	if err != nil || len(again.Transcripts) != 0 {
		t.Fatalf("second deletion: %+v %v", again, err)
	}
	missing, err := s.DeleteTranscripts("/synthetic/moved.json", nil, now, false)
	if err != nil || len(missing.Transcripts) != 0 {
		t.Fatalf("missing subject: %+v %v", missing, err)
	}
	t.Run("resume_after_tombstone", func(t *testing.T) {
		const interrupted = "/synthetic/interrupted.json"
		if err := s.WriteLaunch(interrupted, store.LaunchRecord{Launch: 1}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.WriteTranscript(interrupted, 1, []store.TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`{"text":"synthetic output"}`)}}); err != nil {
			t.Fatal(err)
		}
		if err := s.WriteObservation(interrupted, store.ObservationRecord{Launch: 1, Ended: ended}); err != nil {
			t.Fatal(err)
		}
		tombstone := filepath.Join(launchDir(interrupted, 1), "transcript.deleted.json")
		// This is the durable state left by stopping after tombstone publication.
		const saved = `{"sha256":"e65c5b0ebbc7b9943ba3a956fed04d5b88561af1fb699149fc67c19207ba7e4c","deleted":"2026-12-14T11:00:00Z"}`
		if err := os.WriteFile(tombstone, []byte(saved), 0600); err != nil {
			t.Fatal(err)
		}
		list, err := s.DeleteTranscripts(interrupted, nil, now, false)
		if err != nil || len(list.Transcripts) != 1 || list.Transcripts[0].SHA256 != expectedDigest {
			t.Fatalf("finish half deletion: %+v %v", list, err)
		}
		got, err := s.ReadTombstone(interrupted, 1)
		if err != nil || got.Deleted != "2026-12-14T11:00:00Z" || got.SHA256 != expectedDigest {
			t.Fatalf("existing tombstone changed: %+v %v", got, err)
		}
		if _, err := s.ReadTranscript(interrupted, 1); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("half-deleted transcript survived: %v", err)
		}
	})

}
