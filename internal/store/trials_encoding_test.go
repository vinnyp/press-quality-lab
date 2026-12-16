package store

import (
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"testing"
)

func roundTripTrial[T TrialFile](t *testing.T, kind, want string) {
	t.Helper()
	t.Run(testKindName(kind), func(t *testing.T) {
		v, err := DecodeTrialFile[T]([]byte(want))
		if err != nil {
			t.Fatal(err)
		}
		s := trialStoreForTest(t)
		if err := s.write(s.root, kind, v); err != nil {
			t.Fatal(err)
		}
		got, err := os.ReadFile(filepath.Join(s.root, kind))
		if err != nil {
			t.Fatal(err)
		}
		if string(got) != want {
			t.Fatalf("canonical bytes: %s, want %s", got, want)
		}
		reread, err := DecodeTrialFile[T](got)
		if err != nil {
			t.Fatal(err)
		}
		encoded, err := EncodeTrialFile(s, kind, reread)
		if err != nil {
			t.Fatal(err)
		}
		if string(encoded) != want {
			t.Fatalf("round trip: %s, want %s", encoded, want)
		}
	})
}

func TestTrialFileRoundTrips(t *testing.T) {
	roundTripTrial[LaunchRecord](t, "launch-record", `{"agent":"scripted","check_id":"0000000000000000000000000000000000000000000000000000000000000000","claude_code":null,"condition":"0000000000000000000000000000000000000000000000000000000000000000","cost":null,"declared_count":40,"index":0,"launch":1,"model":"claude-sonnet-5-5","plan_digest":"0000000000000000000000000000000000000000000000000000000000000000","prompt":"find-listing","row":null,"sampling":null,"status":"launched","stop":null,"subject_digest":"0000000000000000000000000000000000000000000000000000000000000000","subject_file":"/synthetic/subject.json","worst_case":"5.78"}`)
	roundTripTrial[ProcessRecord](t, "process-record", `{"pgid":123,"start":"synthetic-start"}`)
	roundTripTrial[PromptSent](t, "prompt-sent", `{"index":0,"launch":1,"sent":"2026-12-13T12:00:00Z"}`)
	roundTripTrial[ObservationRecord](t, "observation-record", `{"agent":"scripted","calls":[{"arguments_sha256":"44136fa355b3678a1146ad16f7e8649e94fb4fc21fe77e8310c060f61caaff8a","fate":"forwarded","message":0,"name":"list"}],"check_id":"0000000000000000000000000000000000000000000000000000000000000000","claude_code_version":null,"condition":"0000000000000000000000000000000000000000000000000000000000000000","cost_charged":"0.1","cost_reported":"0.1","declared_count":40,"end":"result","ended":"2026-12-13T12:00:00Z","errored_row":null,"events":[],"first_call":0,"index":0,"launch":1,"models":["claude-sonnet-5-5"],"outcome":"held","plan_model":"claude-sonnet-5-5","pql_build":"synthetic-build","prompt":"find-listing","recovered":false,"refusals":{"cap":0,"undeclared":0},"sampling":null,"started":"2026-12-13T12:00:00Z","subject_digest":"0000000000000000000000000000000000000000000000000000000000000000","system_prompt":"unknown","tier":"scripted","transcript":{"bytes":0,"file":"transcript.jsonl","sha256":"0000000000000000000000000000000000000000000000000000000000000000"},"upstream":[]}`)
	roundTripTrial[TranscriptLine](t, "transcript-line", `{"channel":"stdout","seq":0,"value":null}`)
	roundTripTrial[TranscriptReference](t, "transcript-reference", `{"bytes":0,"file":"transcript.jsonl","sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`)
	roundTripTrial[DeletionTombstone](t, "deletion-tombstone", `{"deleted":"2026-12-13T12:00:00Z","sha256":"0000000000000000000000000000000000000000000000000000000000000000"}`)
	roundTripTrial[DeletionList](t, "deletion-list", `{"dry_run":true,"transcripts":[{"launch":2,"sha256":"aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"},{"launch":4,"sha256":"bbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbbb"}]}`)
	roundTripTrial[FrozenList](t, "frozen-list", `{"digest":"781743d1d4271e26bd10a8ac2705c0c8db3effdef306c96e77e0d4c27f77e55b","recorded":"2026-12-13T12:00:00Z","served":{"instructions":null,"tools":[{"_meta":{"anthropic/maxResultSizeChars":65536},"annotations":{},"description":"List synthetic items.","inputSchema":{},"name":"list"}]}}`)
	roundTripTrial[PoolSequence](t, "pool-sequence", `{"next":2,"pools":[{"check_id":"0000000000000000000000000000000000000000000000000000000000000000","condition":"0000000000000000000000000000000000000000000000000000000000000000","sequence":1}]}`)
	roundTripTrial[PoolEntry](t, "pool-entry", `{"check_id":"0000000000000000000000000000000000000000000000000000000000000000","condition":"0000000000000000000000000000000000000000000000000000000000000000","sequence":1}`)
	roundTripTrial[PoolCounts](t, "pool-counts", `{"builds":["0000000000000000000000000000000000000000000000000000000000000000"],"cap_refused":0,"counted":1,"ends":{"result":1},"errored":{},"held":1,"sequence":1,"trials":1,"versions":[]}`)
	roundTripTrial[EarlierPool](t, "earlier-pool", `{"condition":"0000000000000000000000000000000000000000000000000000000000000000","counts":{"builds":["0000000000000000000000000000000000000000000000000000000000000000"],"cap_refused":0,"counted":1,"ends":{"result":1},"errored":{},"held":1,"sequence":1,"trials":1,"versions":[]},"judged":true,"sequence":1}`)
}

func TestTrialCanonicalJSON(t *testing.T) {
	s := trialStoreForTest(t)
	v := TranscriptLine{Channel: "stdout", Value: json.RawMessage(`{"z":1e0,"a":"<>&","\ue000":0,"\ud800\udc00":0}`)}
	data, err := EncodeTrialFile(s, "transcript-line", v)
	if err != nil {
		t.Fatal(err)
	}
	const want = `{"channel":"stdout","seq":0,"value":{"a":"<>&","z":1,"𐀀":0,"":0}}`
	if string(data) != want {
		t.Fatalf("canonical JSON: %s, want %s", data, want)
	}
}

func TestTrialTranscriptJSONLines(t *testing.T) {
	s := trialStoreForTest(t)
	const subject = "/synthetic/subject.json"
	if err := s.WriteLaunch(subject, LaunchRecord{Launch: 1}); err != nil {
		t.Fatal(err)
	}
	badUTF8 := "synthetic\xfferror"
	lines := []TranscriptLine{{Seq: 0, Channel: "stdout", Value: json.RawMessage(`null`)}, {Seq: 1, Channel: "stderr", Raw: &badUTF8}}
	ref, err := s.WriteTranscript(subject, 1, lines)
	if err != nil {
		t.Fatal(err)
	}
	const want = "{\"channel\":\"stdout\",\"seq\":0,\"value\":null}\n{\"channel\":\"stderr\",\"raw\":\"synthetic�error\",\"seq\":1}\n"
	data, err := os.ReadFile(filepath.Join(s.launchDir(subject, 1), "transcript.jsonl"))
	if err != nil {
		t.Fatal(err)
	}
	if string(data) != want {
		t.Fatalf("JSON Lines: %q, want %q", data, want)
	}
	if ref.File != "transcript.jsonl" || ref.Bytes != uint64(len(want)) || ref.SHA256 != fmt.Sprintf("%x", sha256.Sum256([]byte(want))) {
		t.Fatalf("transcript reference: %+v", ref)
	}
	read, err := s.ReadTranscript(subject, 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(read) != 2 || string(read[0].Value) != "null" || read[1].Raw == nil || *read[1].Raw != "synthetic�error" {
		t.Fatalf("transcript read: %+v", read)
	}
}
