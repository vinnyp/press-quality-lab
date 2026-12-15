package store

import (
	"bytes"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"testing"
	"time"
)

func TestTrialBounds(t *testing.T) {
	for _, kind := range []string{"calls", "upstream", "events", "models"} {
		t.Run(kind, func(t *testing.T) {
			for _, size := range []int{4096, 4097} {
				v := ObservationRecord{}
				switch kind {
				case "calls":
					v.Calls = make([]TrialCall, size)
					v.Calls[4095].Name = "last_kept"
					if size > 4096 {
						v.Calls[4096].Name = "excluded"
					}
				case "upstream":
					v.Upstream = make([]TrialUpstream, size)
					v.Upstream[4095].Class = "last_kept"
					if size > 4096 {
						v.Upstream[4096].Class = "excluded"
					}
				case "events":
					v.Events = make([]TrialEvent, size)
					v.Events[4095].Row = "last_kept"
					if size > 4096 {
						v.Events[4096].Row = "excluded"
					}
				case "models":
					v.Models = make([]string, size)
					v.Models[4095] = "last_kept"
					if size > 4096 {
						v.Models[4096] = "excluded"
					}
				}
				if got := BoundTrialEntries(&v); got != (size == 4097) {
					t.Fatalf("size %d: exceeded=%v", size, got)
				}
				if len(v.Calls) > 4096 || len(v.Upstream) > 4096 || len(v.Events) > 4096 || len(v.Models) > 4096 {
					t.Fatal("overflow retained")
				}
				data, err := json.Marshal(v)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Contains(data, []byte("last_kept")) || bytes.Contains(data, []byte("excluded")) {
					t.Fatal("wrong prefix retained")
				}
			}
		})
	}
	t.Run("stream_bytes", func(t *testing.T) {
		b := TranscriptBudget{}
		if !b.Keep(67108863) || !b.Keep(1) || b.Bytes != 67108864 || b.Truncated {
			t.Fatalf("boundary: %+v", b)
		}
		if b.Keep(1) || !b.Truncated || b.Keep(0) || b.Bytes != 67108864 {
			t.Fatalf("overflow: %+v", b)
		}
		b = TranscriptBudget{}
		if b.Keep(67108865) || b.Keep(1) || b.Bytes != 0 {
			t.Fatalf("crossing line: %+v", b)
		}
	})
}

func TestTrialRootsAndModes(t *testing.T) {
	parent := t.TempDir()
	engine, err := New(filepath.Join(parent, "engine"))
	if err != nil {
		t.Fatal(err)
	}
	live, err := engine.LiveTrials(nil)
	if err != nil {
		t.Fatal(err)
	}
	resolvedEngine, err := filepath.EvalSymlinks(engine.root)
	if err != nil {
		t.Fatal(err)
	}
	if live.root != filepath.Join(resolvedEngine, "steering") {
		t.Fatal(live.root)
	}
	alias := filepath.Join(parent, "alias")
	if err := os.Symlink(live.root, alias); err != nil {
		t.Fatal(err)
	}
	for _, root := range []string{live.root, filepath.Join(live.root, "future"), alias, filepath.Join(alias, "future", "nested")} {
		if _, err := engine.ScriptedTrials(root, nil); err == nil {
			t.Fatalf("accepted live root %s", filepath.Base(root))
		}
	}
	sibling := filepath.Join(engine.root, "steering_other")
	scripted, err := engine.ScriptedTrials(sibling, nil)
	if err != nil {
		t.Fatal(err)
	}
	const subject = "/synthetic/subject.json"
	if err := scripted.WriteLaunch(subject, LaunchRecord{Launch: 1}); err != nil {
		t.Fatal(err)
	}
	key := fmt.Sprintf("%x", sha256.Sum256([]byte(subject)))
	for _, path := range []string{scripted.root, filepath.Join(scripted.root, key), filepath.Join(scripted.root, key, "1")} {
		info, err := os.Stat(path)
		if err != nil {
			t.Fatal(err)
		}
		if info.Mode().Perm() != 0700 {
			t.Fatalf("directory mode: %o", info.Mode().Perm())
		}
	}
	info, err := os.Stat(filepath.Join(scripted.root, key, "1", "launch.json"))
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0600 {
		t.Fatalf("file mode: %o", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(live.root, "future")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("refusal created live path: %v", err)
	}
}

func TestTrialFrozenHistory(t *testing.T) {
	s := trialStoreForTest(t)
	const subject = "/synthetic/subject.json"
	for _, digest := range []string{"first", "second", "third"} {
		if err := s.WriteFrozen(subject, FrozenList{Digest: digest, Served: json.RawMessage(`{"instructions":null,"tools":[]}`)}); err != nil {
			t.Fatal(err)
		}
	}
	for i, want := range []string{"third", "first", "second"} {
		got, err := s.ReadFrozen(subject, uint64(i))
		if err != nil {
			t.Fatal(err)
		}
		if got.Digest != want {
			t.Fatalf("history %d: %s, want %s", i, got.Digest, want)
		}
	}
}

func TestTrialTranscriptDeletion(t *testing.T) {
	const subject = "/synthetic/subject.json"
	s := trialStoreForTest(t)
	now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
	ended := now.Add(-time.Hour).Format(time.RFC3339)
	for _, n := range []uint64{10, 2, 1, 3} {
		if err := s.WriteLaunch(subject, LaunchRecord{Launch: n}); err != nil {
			t.Fatal(err)
		}
		ref, err := s.WriteTranscript(subject, n, []TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`{"text":"synthetic output"}`)}})
		if err != nil {
			t.Fatal(err)
		}
		if n == 3 {
			continue
		} // An uncommitted partial transcript is kept.
		observation := ObservationRecord{Launch: n, Ended: ended, Transcript: &ref}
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
	pools := PoolSequence{Next: 2, Pools: []PoolEntry{{CheckID: "check", Condition: "condition", Sequence: 1}}}
	if err := s.WritePools(subject, pools); err != nil {
		t.Fatal(err)
	}
	preserved := map[string][]byte{}
	for _, path := range []string{filepath.Join(s.pathDir(subject), "pools.json"), filepath.Join(s.launchDir(subject, 1), "observation.json"), filepath.Join(s.launchDir(subject, 2), "observation.json"), filepath.Join(s.launchDir(subject, 1), "launch.json")} {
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
		if _, err := os.Stat(filepath.Join(s.launchDir(subject, n), "transcript.jsonl")); err != nil {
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
		if _, err := os.Stat(filepath.Join(s.launchDir(subject, entry.Launch), "transcript.jsonl")); !errors.Is(err, os.ErrNotExist) {
			t.Fatalf("transcript survived: %v", err)
		}
	}
	for _, n := range []uint64{3, 10} {
		if _, err := os.Stat(filepath.Join(s.launchDir(subject, n), "transcript.jsonl")); err != nil {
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
}

func TestTrialDeletionInterrupted(t *testing.T) {
	const subject = "/synthetic/subject.json"
	for _, mode := range []string{"before_tombstone", "after_tombstone"} {
		t.Run(mode, func(t *testing.T) {
			s := trialStoreForTest(t)
			if err := s.WriteTrial(subject, LaunchRecord{Launch: 1}, nil, PromptSent{Launch: 1}, []TranscriptLine{{Channel: "stdout", Value: json.RawMessage(`null`)}}, ObservationRecord{Launch: 1}); err != nil {
				t.Fatal(err)
			}
			fault := errors.New("deletion interrupted")
			if mode == "before_tombstone" {
				s.io = &fileIO{rename: func(from, to string) error {
					if filepath.Base(to) == "transcript.deleted.json" {
						return fault
					}
					return os.Rename(from, to)
				}}
			} else {
				s.afterWrite = func(string) error { return fault }
			}
			now := time.Date(2026, 12, 14, 12, 0, 0, 0, time.UTC)
			list, err := s.DeleteTranscripts(subject, nil, now, false)
			if !errors.Is(err, fault) || len(list.Transcripts) != 0 {
				t.Fatalf("deletion fault: %+v %v", list, err)
			}
			if _, err := s.ReadTranscript(subject, 1); err != nil {
				t.Fatal("interrupted deletion removed transcript", err)
			}
			tombstone, err := s.ReadTombstone(subject, 1)
			if mode == "before_tombstone" && !errors.Is(err, os.ErrNotExist) {
				t.Fatalf("tombstone published: %v", err)
			}
			if mode == "after_tombstone" && (err != nil || tombstone.Deleted != now.Format(time.RFC3339)) {
				t.Fatalf("tombstone missing: %+v %v", tombstone, err)
			}
			s.io = nil
			s.afterWrite = nil
			list, err = s.DeleteTranscripts(subject, nil, now.Add(time.Hour), false)
			if err != nil || len(list.Transcripts) != 1 {
				t.Fatalf("resume deletion: %+v %v", list, err)
			}
			if mode == "after_tombstone" {
				resumed, err := s.ReadTombstone(subject, 1)
				if err != nil || resumed != tombstone {
					t.Fatalf("existing tombstone changed: %+v %v", resumed, err)
				}
			}
		})
	}
}
