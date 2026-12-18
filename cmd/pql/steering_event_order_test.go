package main

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringInterleavedEventCalls(t *testing.T) {
	lines := []string{
		`{"type":"assistant","message":{"id":"A","model":"model","content":[{"type":"text","text":"start"}]}}`,
		`{"type":"assistant","message":{"id":"B","model":"model","content":[{"type":"tool_use","id":"b","name":"mcp__service__other","input":{}}]}}`,
		`{"type":"assistant","message":{"id":"A","model":"model","content":[{"type":"tool_use","id":"a","name":"mcp__service__good","input":{}}]}}`,
		`{"type":"user","message":{"content":[{"type":"tool_result","tool_use_id":"b","content":"B","is_error":true},{"type":"tool_result","tool_use_id":"a","content":"A","is_error":false}]}}`,
		`{"type":"result","subtype":"success","is_error":false}`,
	}
	parser := steering.NewStream([]string{"good", "other"})
	trial := steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}}
	for _, line := range lines {
		parser.Line([]byte(line), uint64(len(line)+1))
		trial.Arrivals = append(trial.Arrivals, steeringArrival{Channel: "stdout", Text: line})
	}
	trial.Observations = parser.Finish("no_result")
	trial.Journal = []gateway.CallRecord{
		{Tool: "other", Arguments: json.RawMessage(`{}`), Result: json.RawMessage(`{"content":"B","isError":true}`), Outcome: "forwarded"},
		{Tool: "good", Arguments: json.RawMessage(`{}`), Result: json.RawMessage(`{"content":"A","isError":false}`), Outcome: "forwarded", CredentialSeen: true},
	}
	facts, err := steeringTrialFacts(trial, []string{"good", "other"}, []string{"good"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	if len(facts.Journal) != 2 || facts.Journal[0].EventCall == nil || *facts.Journal[0].EventCall != 1 || facts.Journal[1].EventCall == nil || *facts.Journal[1].EventCall != 0 {
		t.Fatalf("attribution: %+v", facts.Journal)
	}
	decision, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	if decision.Outcome != "held" || len(decision.Events) != 2 || decision.Events[0].Row != "subject_credential_seen" || decision.Events[0].Call == nil || *decision.Events[0].Call != 0 || decision.Events[1].Row != "subject_error" || decision.Events[1].Call == nil || *decision.Events[1].Call != 1 {
		t.Fatalf("decision: %+v", decision)
	}
}
