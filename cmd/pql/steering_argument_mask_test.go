package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/record"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringClaudeArgumentDigest(t *testing.T) {
	for _, row := range []struct{ name, credential, arguments, stored, masked string }{
		{"Plain", "synthetic_claude", `{"v":"synthetic_claude","subject":"synthetic_subject"}`, `{"subject":"*****************","v":"****************"}`, "****************"},
		{"Escaped", `synthetic&<>\u0041`, `{"v":"synthetic\u0026\u003c\u003e\\u0041","subject":"synthetic_subject"}`, `{"subject":"*****************","v":"******************"}`, "******************"},
		{"Numeric", "9876543210123456789", `{"v":9876543210123456789,"subject":"synthetic_subject"}`, `{"subject":"*****************","v":"*******************"}`, "*******************"},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := livemask.New(nil, nil)
			m.AddValue("synthetic_subject")
			root := filepath.Join(t.TempDir(), "trials")
			s, err := store.NewTrialStore(root, "", m)
			if err != nil {
				t.Fatal(err)
			}
			s.SetClaudeCredential(livemask.NewClaudeCredential(row.credential))
			const subject = "/synthetic/subject.json"
			if err := s.WriteLaunch(subject, store.LaunchRecord{Launch: 1}); err != nil {
				t.Fatal(err)
			}
			raw := json.RawMessage(row.arguments)
			journal, err := json.Marshal(gateway.CallRecord{Tool: "echo", Arguments: raw, Outcome: gateway.OutcomeForwarded})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := s.WriteTranscript(subject, 1, []store.TranscriptLine{{Channel: "journal", Value: journal}}); err != nil {
				t.Fatal(err)
			}
			paths, err := filepath.Glob(filepath.Join(root, "*", "*", "transcript.jsonl"))
			if err != nil {
				t.Fatal(err)
			}
			if len(paths) != 1 {
				t.Fatalf("transcripts: %v", paths)
			}
			data, err := os.ReadFile(paths[0])
			if err != nil {
				t.Fatal(err)
			}
			var line struct {
				Value struct {
					Arguments json.RawMessage `json:"arguments"`
				} `json:"value"`
			}
			if err := json.Unmarshal(data, &line); err != nil {
				t.Fatal(err)
			}
			if string(line.Value.Arguments) != row.stored {
				t.Fatalf("stored arguments %s, want %s", line.Value.Arguments, row.stored)
			}
			trial := steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{Calls: []agent.Call{{Name: "echo", Arguments: raw}}}, Journal: []gateway.CallRecord{{Tool: "echo", Arguments: raw, Outcome: gateway.OutcomeForwarded}}}
			trial.Observations.Messages = []agent.Message{{Value: json.RawMessage(`{"content":[{"type":"tool_use","id":"call_one","name":"mcp__service__echo"}]}`)}}
			resultText, err := json.Marshal(row.credential)
			if err != nil {
				t.Fatal(err)
			}
			trial.Arrivals = []steeringArrival{{Channel: "stdout", Text: `{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"call_one","content":[{"type":"text","text":"` + row.masked + `"}]}]}}`}}
			trial.Journal[0].Result = json.RawMessage(`{"content":[{"type":"text","text":` + string(resultText) + `}]}`)
			source := &liveCommandSource{streamMasker: record.NewMasker(nil, nil)}
			source.streamMasker.SetLive(m)
			facts, err := steeringRunTrialFacts(trial, []string{"echo"}, []string{"echo"}, nil, source, s)
			if err != nil {
				t.Fatal(err)
			}
			decision, err := steering.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			want := sha256.Sum256([]byte(row.stored))
			if len(decision.Calls) != 1 || decision.Calls[0].ArgumentsSHA256 != hex.EncodeToString(want[:]) {
				t.Fatalf("call digest differs from stored journal: %+v", decision.Calls)
			}
			if len(facts.Journal) != 1 || facts.Journal[0].EventCall == nil || *facts.Journal[0].EventCall != 0 {
				t.Fatal("masked tool result did not pair with its journal entry")
			}
		})
	}
}

// trialArgumentMasker gives decision fixtures the same credential-aware path as storage.
func trialArgumentMasker(t *testing.T, m *livemask.Masker) func(json.RawMessage) ([]byte, error) {
	t.Helper()
	s, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", m)
	if err != nil {
		t.Fatal(err)
	}
	s.SetClaudeCredential(livemask.NewClaudeCredential("synthetic-claude-credential"))
	return s.MaskArguments
}
