package store

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
)

func trialStoreForTest(t *testing.T) *TrialStore {
	t.Helper()
	root := filepath.Join(t.TempDir(), "trials")
	s, err := NewTrialStore(root, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestTrialCommitOrder(t *testing.T) {
	names := []string{"launch.json", "process.json", "sent.json", "transcript.jsonl", "observation.json"}
	states := []LaunchState{LaunchOnly, LaunchOnly, MarkedWithoutRecord, MarkedWithoutRecord, Committed}
	for stop := range names {
		t.Run([]string{"launch", "process", "sent", "transcript", "observation"}[stop], func(t *testing.T) {
			s := trialStoreForTest(t)
			interrupted := errors.New("interrupted")
			var written []string
			s.afterWrite = func(kind string) error {
				written = append(written, kind)
				if len(written) == stop+1 {
					return interrupted
				}
				return nil
			}
			err := s.WriteTrial("/synthetic/subject.json", LaunchRecord{Launch: 1}, &ProcessRecord{PGID: 12, Start: "start"}, PromptSent{Launch: 1}, nil, ObservationRecord{Launch: 1})
			if !errors.Is(err, interrupted) {
				t.Fatalf("write: %v", err)
			}

			launches, err := s.Launches("/synthetic/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			if len(launches) != 1 || launches[0].State != states[stop] {
				t.Fatalf("classification: %+v, want %s", launches, states[stop])
			}
			if !reflect.DeepEqual(written, names[:stop+1]) {
				t.Fatalf("write order: %v, want %v", written, names[:stop+1])
			}
			dir := s.launchDir("/synthetic/subject.json", 1)
			for i, name := range names {
				_, err := os.Stat(filepath.Join(dir, name))
				if i <= stop && err != nil {
					t.Fatalf("missing %s: %v", name, err)
				}
				if i > stop && !errors.Is(err, os.ErrNotExist) {
					t.Fatalf("unexpected %s: %v", name, err)
				}
			}
		})
	}
}

func TestTrialDirectorySync(t *testing.T) {
	s := trialStoreForTest(t)
	failed := errors.New("directory sync failed")
	s.io = &fileIO{syncDirectory: func(string) error { return failed }}
	err := s.WriteLaunch("/synthetic/subject.json", LaunchRecord{Launch: 1})
	if !errors.Is(err, failed) {
		t.Fatalf("directory fsync not propagated: %v", err)
	}
}

func TestTrialCredentialScan(t *testing.T) {
	const secret = "synthetic-claude-credential"
	rows := []struct {
		kind  string
		value any
	}{
		{"launch.json", LaunchRecord{Launch: 1, Prompt: secret}},
		{"process.json", ProcessRecord{PGID: 1, Start: secret}},
		{"sent.json", PromptSent{Launch: 1, Sent: secret}},
		{"transcript.jsonl", TranscriptLine{Channel: "stderr", Raw: ptrTrial(secret)}},
		{"observation.json", ObservationRecord{Launch: 1, PQLBuild: ptrTrial(secret)}},
		{"frozen.json", FrozenList{Served: json.RawMessage(`{"instructions":"` + secret + `","tools":[]}`)}},
		{"pools.json", PoolSequence{Next: 2, Pools: []PoolEntry{{CheckID: secret, Condition: "condition", Sequence: 1}}}},
		{"transcript.deleted.json", DeletionTombstone{SHA256: secret}},
		{"deletion-list", DeletionList{Transcripts: []DeletedTranscript{{Launch: 1, SHA256: secret}}}},
		{"transcript-reference", TranscriptReference{File: "transcript.jsonl", SHA256: secret}},
		{"pool-entry", PoolEntry{CheckID: secret, Sequence: 1}},
		{"pool-counts", PoolCounts{Versions: []string{secret}}},
		{"earlier-pool", EarlierPool{Condition: secret}},
	}
	for _, row := range rows {
		kind := row.kind
		t.Run(testKindName(kind), func(t *testing.T) {
			s := trialStoreForTest(t)
			s.masker = livemask.New([]livemask.Credential{{Value: secret}}, nil)
			// Fault injection leaves the known credential behind after masking.
			s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
			dir, write := credentialArtifactWriter(t, s, kind, row.value)
			err := write()
			var fault *ErrMaskingUnconfirmed
			if !errors.As(err, &fault) || fault.Kind != kind {
				t.Fatalf("scan accepted credential: %v", err)
			}
			entries, err := os.ReadDir(dir)
			if err != nil || len(entries) != 0 {
				t.Fatalf("scan wrote bytes: %v %v", entries, err)
			}
			s.maskValue = nil
			if err := write(); err != nil {
				t.Fatal(err)
			}
			data, err := os.ReadFile(filepath.Join(dir, kind))
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(data, []byte(strings.Repeat("*", len(secret)))) || bytes.Contains(data, []byte(secret)) {
				t.Fatalf("masked artifact: %s", data)
			}
		})
	}
}

func testKindName(s string) string {
	out := []byte(s)
	for i, c := range out {
		if c == '.' || c == '-' {
			out[i] = '_'
		}
	}
	return string(out)
}

func ptrTrial[T any](v T) *T { return &v }

func TestTrialScanKeepsEarlierFiles(t *testing.T) {
	s := trialStoreForTest(t)
	const subject = "/synthetic/subject.json"
	const secret = "synthetic-claude-credential"
	if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(s.launchDir(subject, 1), "launch.json")
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	s.masker = livemask.New([]livemask.Credential{{Value: secret}}, nil)
	s.maskValue = func(raw string) (string, []livemask.Span) { return raw, nil }
	err = s.WriteProcess(subject, 1, ProcessRecord{PGID: 1, Start: secret})
	var fault *ErrMaskingUnconfirmed
	if !errors.As(err, &fault) {
		t.Fatalf("scan fault: %v", err)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(before, after) {
		t.Fatal("prior launch changed")
	}
	entries, err := os.ReadDir(s.launchDir(subject, 1))
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "launch.json" {
		t.Fatalf("failed write left bytes: %v", entries)
	}
}

func TestTrialMaskingValues(t *testing.T) {
	for _, secret := range []string{"synthetic-claude-credential", `synthetic<&>\credential`, "123456789"} {
		t.Run(testKindName(fmt.Sprintf("length_%d", len(secret))), func(t *testing.T) {
			s := trialStoreForTest(t)
			s.masker = livemask.New([]livemask.Credential{{Value: secret}}, nil)
			raw, err := json.Marshal(map[string]any{secret: secret, "nested": []any{secret}})
			if err != nil {
				t.Fatal(err)
			}
			if secret == "123456789" {
				raw = []byte(`{"nested":123456789}`)
			}
			encoded, err := EncodeTrialFile(s, "transcript-line", TranscriptLine{Channel: "stdout", Value: raw})
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Contains(encoded, []byte(`"value":`)) || !bytes.Contains(encoded, []byte(`"nested":`)) || !bytes.Contains(encoded, []byte(strings.Repeat("*", len(secret)))) || bytes.Contains(encoded, []byte(secret)) {
				t.Fatalf("mask: %s", encoded)
			}
		})
	}
	s := trialStoreForTest(t)
	encoded, err := EncodeTrialFile(s, "transcript-line", TranscriptLine{Channel: "stdout", Value: json.RawMessage(`"sk-ant-abcdefghijklmnopqrst"`)})
	if err != nil {
		t.Fatal(err)
	}
	if string(encoded) != `{"channel":"stdout","seq":0,"value":"***************************"}` {
		t.Fatalf("Anthropic shape: %s", encoded)
	}
}

// Exercise the lifecycle writers for physical files, and their shared typed
// encoding boundary for artifact components without standalone store files.
func credentialArtifactWriter(t *testing.T, s *TrialStore, kind string, v any) (string, func() error) {
	t.Helper()
	const subject = "/synthetic/subject.json"
	dir := s.root
	switch kind {
	case "launch.json", "process.json", "sent.json", "transcript.jsonl", "observation.json":
		var err error
		dir, err = s.directory(subject, 1)
		if err != nil {
			t.Fatal(err)
		}
	case "frozen.json", "pools.json":
		var err error
		dir, err = s.directory(subject, 0)
		if err != nil {
			t.Fatal(err)
		}
	}
	write := func() error { return s.write(dir, kind, v) }
	switch x := v.(type) {
	case LaunchRecord:
		write = func() error { return s.WriteLaunch(subject, x) }
	case ProcessRecord:
		write = func() error { return s.WriteProcess(subject, 1, x) }
	case PromptSent:
		write = func() error { return s.WritePromptSent(subject, x) }
	case TranscriptLine:
		write = func() error { _, err := s.WriteTranscript(subject, 1, []TranscriptLine{x}); return err }
	case ObservationRecord:
		write = func() error { return s.WriteObservation(subject, x) }
	case FrozenList:
		write = func() error { return s.WriteFrozen(subject, x) }
	case PoolSequence:
		write = func() error { return s.WritePools(subject, x) }
	}
	return dir, write
}
