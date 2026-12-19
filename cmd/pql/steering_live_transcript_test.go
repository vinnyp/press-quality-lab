package main

import (
	"encoding/json"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestLiveSteeringTranscript(t *testing.T) {
	trial := steeringTrial{
		Observations: agent.Observations{Text: "Use the tools."},
		Arrivals: []steeringArrival{
			{Channel: "stdin", Text: "Use the tools."},
			{Channel: "stdout", Text: `{"type":"assistant"}`},
			{Channel: "journal", Order: 1},
			{Channel: "stderr", Text: "warning"},
			{Channel: "stdout", Text: "not json"},
			{Channel: "journal", Order: 2},
		},
		Journal: []gateway.CallRecord{
			{Order: 1, Tool: "read", Arguments: json.RawMessage(`{}`), Outcome: gateway.OutcomeForwarded},
			{Order: 2, Tool: "write", Arguments: json.RawMessage(`{}`), Outcome: gateway.OutcomeRefusedAtCap},
		},
	}
	lines, err := liveSteeringTranscript(0, trial)
	if err != nil {
		t.Fatal(err)
	}
	var got []any
	for _, line := range lines {
		raw, e := json.Marshal(line)
		if e != nil {
			t.Fatal(e)
		}
		var value any
		if e = json.Unmarshal(raw, &value); e != nil {
			t.Fatal(e)
		}
		got = append(got, value)
	}
	var want []any
	if err = json.Unmarshal([]byte(`[
 {"seq":0,"channel":"stdin","value":{"text":"Use the tools."}},
 {"seq":1,"channel":"stdout","value":{"type":"assistant"}},
 {"seq":2,"channel":"journal","value":{"order":0,"connection":0,"name":"read","arguments":{},"outcome":"forwarded","window":1}},
 {"seq":3,"channel":"stderr","raw":"warning"},
 {"seq":4,"channel":"stdout","raw":"not json"},
 {"seq":5,"channel":"journal","value":{"order":1,"connection":0,"name":"write","arguments":{},"outcome":"cap","window":null}}
 ]`), &want); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("transcript got %v want %v", got, want)
	}
}

func TestTrialStoreCredentialScanner(t *testing.T) {
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", livemask.New([]livemask.Credential{{Value: "synthetic-subject-key", Secret: true}}, nil))
	if err != nil {
		t.Fatal(err)
	}
	trials.SetClaudeCredential(livemask.New([]livemask.Credential{{Value: "synthetic-claude-key", Secret: true}}, nil))
	for _, text := range []string{"synthetic-subject-key", "synthetic-claude-key", "c3ludGhldGljLWNsYXVkZS1rZXk="} {
		if !trials.ContainsCredential(text) {
			t.Fatalf("credential form not found")
		}
	}
	if trials.ContainsCredential("ordinary output") {
		t.Fatal("ordinary output refused")
	}
}

func TestLiveClaudeCredentialScannerScope(t *testing.T) {
	trials, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", livemask.New([]livemask.Credential{{Value: "synthetic-subject-key", Secret: true}}, nil))
	if err != nil {
		t.Fatal(err)
	}
	if !trials.ContainsCredential("synthetic-subject-key") {
		t.Fatal("fixture subject credential missing")
	}
	a := newSteeringClaude(store.ClaudeCodeCopy{}, "", "", nil, "synthetic-claude-key", "SYNTHETIC_DECLARED_CLAUDE", nil, 0)
	if a.scan("synthetic-subject-key") || !a.scan("synthetic-claude-key") {
		t.Fatal("reader scanner must match only the Claude credential")
	}
	if a.ContainsClaudeCredential("synthetic-subject-key") {
		t.Fatal("subject binding reported as Claude binding")
	}
	if !a.ContainsClaudeCredential("synthetic-claude-key") {
		t.Fatal("Claude binding not reported")
	}
}
