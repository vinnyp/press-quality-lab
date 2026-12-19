//go:build scripted

package main_test

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"testing"

	pql "github.com/vinnyp/press-quality-lab/cmd/pql"
	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringUnjournaledTranscript(t *testing.T) {
	// A completed non-error tool_result with no gateway arrival is neither
	// rejected nor unsent. The script cannot emit this stream shape.
	trial := pql.SteeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "mcp__service__echo_result", Arguments: json.RawMessage(`{}`), Reply: json.RawMessage(`{"isError":false,"content":[]}`)}}}}
	f, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := steering.DecideTrial(f)
	if err != nil {
		t.Fatal(err)
	}
	if d.ErroredRow == nil || *d.ErroredRow != "call_mismatch" || !d.ErrorAfterEnd || d.End != "result" || len(d.Calls) != 1 || d.Calls[0].Fate != "unjournaled" {
		t.Fatalf("decision: %+v", d)
	}
}

func TestSteeringFinalMaskAndWindow(t *testing.T) {
	m := livemask.New(nil, nil)
	m.AddValue("synthetic&value123")
	trial := pql.SteeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo_result", Arguments: json.RawMessage(`{"key":"synthetic&value123"}`)}}}, Journal: []gateway.CallRecord{{Tool: "echo_result", Outcome: gateway.OutcomeForwarded, Arguments: json.RawMessage(`{"key":"synthetic&value123"}`), Result: json.RawMessage(`{"isError":true}`)}}, Exchanges: []relaywire.Exchange{{Invocation: "trial:segment:call:1", Class: "remote-failed", Response: json.RawMessage(`{"status":500}`), Attribution: json.RawMessage(`{"closed":"completed"}`)}}}
	f, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, m, trialArgumentMasker(t, m))
	if err != nil {
		t.Fatal(err)
	}
	d, err := steering.DecideTrial(f)
	if err != nil {
		t.Fatal(err)
	}
	if len(d.Calls) != 1 || d.Calls[0].ArgumentsSHA256 != "df9a66b6db3b152bb0e06cfc78cac219ce7c0dcaac36646759e6eac3108865b7" {
		t.Fatalf("masked arguments: %+v", d.Calls)
	}
	if d.ErroredRow != nil || d.Outcome != "held" || len(d.Events) != 2 || d.Events[0].Row != "subject_error" || d.Events[1].Row != "upstream_failure" || d.Upstream[0].Call == nil || *d.Upstream[0].Call != 0 || *d.Upstream[0].Status != 500 {
		t.Fatalf("decision: %+v", d)
	}
}

func TestSteeringMaskedArgumentValues(t *testing.T) {
	for _, row := range []struct{ name, value, arguments, canonical string }{
		{"escaped_string", `synthetic<&>\value123`, `{"v":"synthetic<\u0026>\\value123"}`, `{"v":"*********************"}`},
		{"numeric", "123456789", `{"v":123456789}`, `{"v":"*********"}`},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := livemask.New(nil, nil)
			m.AddValue(row.value)
			trial := pql.SteeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo_result", Arguments: json.RawMessage(row.arguments), Unsent: true}}}}
			f, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, m, trialArgumentMasker(t, m))
			if err != nil {
				t.Fatal(err)
			}
			d, err := steering.DecideTrial(f)
			if err != nil {
				t.Fatal(err)
			}
			sum := sha256.Sum256([]byte(row.canonical))
			if len(d.Calls) != 1 || d.Calls[0].ArgumentsSHA256 != hex.EncodeToString(sum[:]) {
				t.Fatalf("masked argument digest: %+v", d.Calls)
			}
		})
	}
}

func TestSteeringCredentialEvent(t *testing.T) {
	for _, row := range []struct {
		name               string
		seen, subjectError bool
		want               []string
	}{
		{name: "clean"},
		{name: "credential_result", seen: true, want: []string{"subject_credential_seen"}},
		{name: "credential_error", seen: true, subjectError: true, want: []string{"subject_error", "subject_credential_seen"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			result := json.RawMessage(`{"isError":false}`)
			if row.subjectError {
				result = json.RawMessage(`{"isError":true}`)
			}
			trial := pql.SteeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo_result", Arguments: json.RawMessage(`{}`)}}}, Journal: []gateway.CallRecord{{Tool: "echo_result", Arguments: json.RawMessage(`{}`), Result: result, Outcome: gateway.OutcomeForwarded, CredentialSeen: row.seen}}}
			facts, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
			if err != nil {
				t.Fatal(err)
			}
			decision, err := steering.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			if len(decision.Events) != len(row.want) {
				t.Fatalf("credential event missing or misplaced: %+v; want %v", decision.Events, row.want)
			}
			for i, event := range decision.Events {
				if event.Row != row.want[i] || event.Call == nil || *event.Call != 0 {
					t.Fatalf("credential event missing or misplaced: %+v; want %v", decision.Events, row.want)
				}
			}
		})
	}
}

func TestSteeringRelayCredentialEvent(t *testing.T) {
	for _, row := range []struct {
		name, invocation, body string
		header                 bool
		want                   bool
	}{
		{"lifetime_plain", "trial:segment", "synthetic-issued-session", false, true},
		{"call_percent", "trial:segment:call:1", "%73%79%6E%74%68%65%74%69%63%2D%69%73%73%75%65%64%2D%73%65%73%73%69%6F%6E", false, true},
		{"call_json_escape", "trial:segment:call:1", `\u0073\u0079\u006e\u0074\u0068\u0065\u0074\u0069\u0063\u002d\u0069\u0073\u0073\u0075\u0065\u0064\u002d\u0073\u0065\u0073\u0073\u0069\u006f\u006e`, false, true},
		{"lifetime_header", "trial:segment", "synthetic-issued-session", true, true},
		{"request_only", "trial:segment", "ordinary response", false, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			m := livemask.New([]livemask.Credential{{Value: "synthetic-issued-session"}}, nil)
			response := map[string]any{"status": 200, "body": []byte(row.body)}
			if row.header {
				response["headers"] = map[string][]string{"X-Session": {row.body}}
				response["body"] = []byte("ordinary response")
			}
			raw, err := json.Marshal(response)
			if err != nil {
				t.Fatal(err)
			}
			trial := pql.SteeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo_result", Arguments: json.RawMessage(`{}`)}}}, Journal: []gateway.CallRecord{{Tool: "echo_result", Arguments: json.RawMessage(`{}`), Result: json.RawMessage(`{"content":[],"isError":false}`), Outcome: gateway.OutcomeForwarded}}, Exchanges: []relaywire.Exchange{{Invocation: row.invocation, Class: "answered", Request: json.RawMessage(`{"target":"/items?key=synthetic-issued-session"}`), Response: raw, Attribution: json.RawMessage(`{"closed":"completed"}`)}}}
			facts, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, m, trialArgumentMasker(t, m))
			if err != nil {
				t.Fatal(err)
			}
			d, err := steering.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			want := 0
			if row.want {
				want = 1
			}
			if len(d.Events) != want {
				t.Fatalf("relay credential events = %+v, want %d", d.Events, want)
			}
			if want > 0 {
				e := d.Events[0]
				if e.Row != "subject_credential_seen" || (e.Call == nil) != (row.invocation == "trial:segment") || e.Call != nil && *e.Call != 0 {
					t.Fatalf("relay credential attribution = %+v", e)
				}
			}
		})
	}
}

func TestSteeringEventEmissionPosition(t *testing.T) {
	// LS27 pairs the rejected first emission with the only journal entry for
	// fate, but section 22 attaches evidence to the call whose result it is.
	var trial pql.SteeringTrial
	if err := json.Unmarshal([]byte(`{
 "Snapshot":{"End":"result"},
 "Observations":{
  "Messages":[{"Value":{"id":"message_a","content":[
   {"type":"tool_use","id":"rejected","name":"mcp__service__echo_result","input":{}},
   {"type":"tool_use","id":"sent","name":"mcp__service__echo_result","input":{}}]}}],
  "Calls":[{"Message":0,"Name":"echo_result","Arguments":{},"Rejected":true},
           {"Message":0,"Name":"echo_result","Arguments":{}}]},
 "Arrivals":[
  {"Channel":"stdout","Text":"{\"type\":\"assistant\",\"message\":{\"content\":[{\"type\":\"tool_use\",\"id\":\"rejected\"},{\"type\":\"tool_use\",\"id\":\"sent\"}]}}"},
  {"Channel":"journal","Order":1},
  {"Channel":"stdout","Text":"{\"type\":\"user\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"rejected\",\"is_error\":true}]}}"},
  {"Channel":"stdout","Text":"{\"type\":\"user\",\"message\":{\"content\":[{\"type\":\"tool_result\",\"tool_use_id\":\"sent\",\"content\":[]}]}}"}],
 "Journal":[{"Order":1,"Tool":"echo_result","Arguments":{},"Outcome":"forwarded","Result":{"isError":false,"content":[]},"CredentialSeen":true}],
 "Exchanges":[{"Invocation":"trial:segment:call:1","Class":"remote-failed","Response":{"status":500},"Attribution":{"closed":"completed"}}]
}`), &trial); err != nil {
		t.Fatal(err)
	}
	facts, err := pql.SteeringTrialFacts(trial, []string{"echo_result"}, []string{"echo_result"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	decision, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(decision.Calls) != 2 || decision.Calls[0].Fate != "forwarded" || decision.Calls[1].Fate != "unjournaled" {
		t.Fatalf("fate pairing changed: %+v", decision.Calls)
	}
	if len(decision.Events) != 2 || decision.Events[0].Row != "upstream_failure" || decision.Events[1].Row != "subject_credential_seen" {
		t.Fatalf("events = %+v", decision.Events)
	}
	for _, event := range decision.Events {
		if event.Call == nil || *event.Call != 1 {
			t.Fatalf("event %s call = %v; want emission position 1", event.Row, event.Call)
		}
	}
	if len(decision.Upstream) != 1 || decision.Upstream[0].Call == nil || *decision.Upstream[0].Call != 1 {
		t.Fatalf("upstream = %+v; want emission position 1", decision.Upstream)
	}
}

func trialArgumentMasker(t *testing.T, m *livemask.Masker) func(json.RawMessage) ([]byte, error) {
	t.Helper()
	s, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", m)
	if err != nil {
		t.Fatal(err)
	}
	s.SetClaudeCredential(livemask.NewClaudeCredential("synthetic-claude-credential"))
	return s.MaskArguments
}
