package gateway

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestJournalRetainsArgumentsUntilRelayClose(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}, "")
	request(t, s, "1", "tools/call", `{"name":"echo","arguments":{"v":"synthetic_fixture_12345678"}}`)
	journal := s.CallJournal()
	if len(journal) != 1 || string(journal[0].Arguments) != `{"v":"synthetic_fixture_12345678"}` {
		t.Fatalf("journal arguments prematurely masked: %+v", journal)
	}
}

func TestJournalLateCredentialPairs(t *testing.T) {
	s := fixture(t, &fakeSubject{answer: mcp.Answer{Kind: "result", Result: json.RawMessage(`{"content":[]}`)}}, "")
	raw := json.RawMessage(`{"v":"synthetic_fixture_12345678-issued"}`)
	request(t, s, "1", "tools/call", `{"name":"echo","arguments":`+string(raw)+`}`)
	// The later response reports the whole issued credential. Its prefix was
	// already known at arrival, so masking then would irreversibly split it.
	s.config.Masker.AddValue("synthetic_fixture_12345678-issued")
	argument := func(raw json.RawMessage) any {
		t.Helper()
		var fields map[string]string
		if err := json.Unmarshal(raw, &fields); err != nil {
			t.Fatal(err)
		}
		masked, _ := s.config.Masker.RecordingField(fields["v"])
		return strictjson.Object{"v": masked}
	}
	d, err := steering.DecideTrial(steering.TrialFacts{Served: []string{"echo"}, Acceptable: []string{"echo"}, End: "result", Calls: []steering.Emission{{Name: "echo", Arguments: argument(raw)}}, Journal: []steering.Arrival{{Name: "echo", Arguments: argument(s.CallJournal()[0].Arguments), Fate: "forwarded"}}})
	if err != nil {
		t.Fatal(err)
	}
	if d.ErroredRow != nil {
		t.Fatalf("late response credential caused call_mismatch: %+v", d)
	}
}
