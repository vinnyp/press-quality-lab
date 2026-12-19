package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestLiveSteeringTranscriptStrictJSON(t *testing.T) {
	for _, row := range []struct {
		name, text string
		raw        bool
	}{
		{"Object", `{"a":1}`, false},
		{"Null", `null`, false},
		{"DepthLimit", strings.Repeat("[", 9999) + "0" + strings.Repeat("]", 9999), false},
		{"DepthOver", strings.Repeat("[", 10000) + "0" + strings.Repeat("]", 10000), true},
		{"DepthOverOne", strings.Repeat("[", 10001) + "0" + strings.Repeat("]", 10001), true},
		{"Deep", strings.Repeat("[", 20000) + "0" + strings.Repeat("]", 20000), true},
		{"InexactInteger", `9007199254740993`, true},
		{"Overflow", `1e400`, true},
		{"SurrogatePair", `"\ud800\udc00"`, false},
		{"DuplicateKey", `{"a":1,"a":2}`, true},
		{"LoneSurrogate", `"\ud800"`, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			lines, err := liveSteeringTranscript(0, steeringTrial{Arrivals: []steeringArrival{{Channel: "stdout", Text: row.text, Bytes: uint64(len(row.text) + 1)}}})
			if err != nil {
				t.Fatal(err)
			}
			if len(lines) != 1 {
				t.Fatalf("lines = %d", len(lines))
			}
			want := store.TranscriptLine{Seq: 0, Channel: "stdout"}
			if row.raw {
				want.Raw = &row.text
			} else {
				want.Value = json.RawMessage(row.text)
			}
			if !reflect.DeepEqual(lines[0], want) {
				t.Errorf("wrong transcript representation: raw=%v", lines[0].Raw != nil)
			}
			trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", nil)
			if err != nil {
				t.Fatal(err)
			}
			const subject = "/synthetic/subject.json"
			if err := trials.WriteTrial(subject, store.LaunchRecord{Launch: 1}, nil, store.PromptSent{Launch: 1}, lines, store.ObservationRecord{Launch: 1}); err != nil {
				t.Fatal(err)
			}
			observation, err := trials.ReadObservation(subject, 1)
			if err != nil || observation.Transcript == nil || observation.Transcript.File != "transcript.jsonl" {
				t.Fatalf("trial not committed with transcript: %+v %v", observation, err)
			}
			stored, err := trials.ReadTranscript(subject, 1)
			if err != nil {
				t.Fatal(err)
			}
			if len(stored) != 1 || (stored[0].Raw != nil) != row.raw {
				t.Fatalf("stored representation: %+v", stored)
			}
			if row.name == "DepthLimit" && string(stored[0].Value) != row.text {
				t.Fatal("value line changed")
			}
			if row.raw && *stored[0].Raw != row.text {
				t.Fatal("raw line changed")
			}
		})
	}
}
