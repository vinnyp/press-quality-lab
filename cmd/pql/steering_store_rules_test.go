package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/gateway"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
	"github.com/vinnyp/press-quality-lab/internal/store"
)

func TestSteeringStoreArgumentDigest(t *testing.T) {
	for _, value := range []string{"sk-ant-" + strings.Repeat("x", 24), "synthetic-late-response"} {
		t.Run(strings.ReplaceAll(value[:7], "-", "_"), func(t *testing.T) {
			m := livemask.New(nil, nil)
			raw, err := json.Marshal(map[string]string{"v": value})
			if err != nil {
				t.Fatal(err)
			}
			// The relay learns the response credential after the gateway call finished.
			if !strings.HasPrefix(value, "sk-ant-") {
				m.AddValue(value)
			}
			trial := steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo", Arguments: raw}}}, Journal: []gateway.CallRecord{{Tool: "echo", Arguments: raw, Outcome: gateway.OutcomeForwarded}}}
			facts, err := steeringTrialFacts(trial, []string{"echo"}, []string{"echo"}, nil, m, trialArgumentMasker(t, m))
			if err != nil {
				t.Fatal(err)
			}
			d, err := steering.DecideTrial(facts)
			if err != nil {
				t.Fatal(err)
			}
			if d.ErroredRow != nil {
				t.Fatalf("late credential caused mismatch: %+v", d)
			}
			s, err := store.NewTrialStore(filepath.Join(t.TempDir(), "trials"), "", m)
			if err != nil {
				t.Fatal(err)
			}
			encoded, err := store.EncodeTrialFile(s, "journal", store.TranscriptLine{Seq: 0, Channel: "journal", Value: raw})
			if err != nil {
				t.Fatal(err)
			}
			var line struct {
				Value json.RawMessage `json:"value"`
			}
			if err := json.Unmarshal(encoded, &line); err != nil {
				t.Fatal(err)
			}
			// Outside a recording set, QL23 requires asterisks in durable fields.
			masked := `{"v":"*******************************"}`
			if value == "synthetic-late-response" {
				masked = `{"v":"***********************"}`
			}
			want := sha256.Sum256([]byte(masked))
			actual := sha256.Sum256(line.Value)
			if actual != want || len(d.Calls) != 1 || d.Calls[0].ArgumentsSHA256 != hex.EncodeToString(want[:]) {
				t.Fatalf("argument digest differs from stored journal: calls=%+v stored=%s", d.Calls, line.Value)
			}
		})
	}
}

func TestSteeringServedModelNormalization(t *testing.T) {
	models := []string{"", strings.Repeat("a", 65), "bad/model", "é", "<synthetic>", "Model._:-09", strings.Repeat("a", 64)}
	f, err := steeringTrialFacts(steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{Models: models}}, nil, nil, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	want := []string{"unrecognised", "unrecognised", "unrecognised", "unrecognised", "<synthetic>", "Model._:-09", strings.Repeat("a", 64)}
	if strings.Join(f.Models, "|") != strings.Join(want, "|") {
		t.Fatalf("served models = %q; want %q", f.Models, want)
	}
}

func TestSteeringInterleavedRelayEvents(t *testing.T) {
	capture, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil), DisableSetBound: true, SteeringTransient: true})
	if err != nil {
		t.Fatal(err)
	}
	source := &liveCommandSource{conformanceClosed: true, steeringStore: capture}
	exchange := func(invocation string, status int) {
		t.Helper()
		response, err := json.Marshal(map[string]int{"status": status})
		if err != nil {
			t.Fatal(err)
		}
		if err := source.Observe(&relaywire.Exchange{Invocation: invocation, Class: "remote-failed", Request: json.RawMessage(`{"method":"GET","target":"/prefix/api/widgets","headers":{},"body":null}`), Timing: json.RawMessage(`{"start":0,"end":1,"own":1}`), Response: response, Attribution: json.RawMessage(`{"closed":"completed"}`)}); err != nil {
			t.Fatal(err)
		}
	}
	exchange("trial:segment:call:1", 500)
	refusal := &relaywire.Refusal{Record: json.RawMessage(`{"invocation":"trial:segment:call:1","rule":"QL29","status":409,"request":{"method":"GET","target":"/prefix/api/widgets","headers":{},"body":""}}`)}
	if err := source.Observe(refusal); err != nil {
		t.Fatal(err)
	}
	if err := source.Refusal(refusal, livecapture.RelayRefusalContext{Key: json.RawMessage(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`)}); err != nil {
		t.Fatal(err)
	}

	exchange("trial:segment:call:1", 502)
	// Another trial's arrival is excluded without disturbing the order.
	exchange("trial:other:call:1", 503)
	xs, rs, order := source.steeringReports("segment")
	raw := json.RawMessage(`{}`)
	trial := steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result", Calls: []agent.Call{{Name: "echo", Arguments: raw}}}, Journal: []gateway.CallRecord{{Tool: "echo", Arguments: raw, Outcome: gateway.OutcomeForwarded}}, Exchanges: xs, Refusals: rs, ReportOrder: order}
	facts, err := steeringTrialFacts(trial, []string{"echo"}, []string{"echo"}, nil, livemask.New(nil, nil), trialArgumentMasker(t, livemask.New(nil, nil)))
	if err != nil {
		t.Fatal(err)
	}
	d, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	var rows []string
	for _, event := range d.Events {
		rows = append(rows, event.Row)
	}
	if strings.Join(rows, ",") != "upstream_failure,relay_refused,upstream_failure" {
		t.Fatalf("interleaved relay events = %v", rows)
	}
	if len(d.Upstream) != 2 || *d.Upstream[0].Status != 500 || *d.Upstream[1].Status != 502 {
		t.Fatalf("upstream order = %+v", d.Upstream)
	}
}
