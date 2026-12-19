package main

import (
	"encoding/json"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/agent"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/steering"
)

func TestSteeringShortResponseCredentialReachesDecision(t *testing.T) {
	masker := livemask.New(nil, nil)
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: masker, DisableSetBound: true, Response: livemask.HeaderPolicy{Response: true, ResponseCredentials: []string{"x-issued"}}})
	if err != nil {
		t.Fatal(err)
	}
	if err := store.OpenInvocation("trial:segment", livecapture.RelayRefusalContext{Key: []byte(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`), TargetPrefix: "/prefix/segment"}); err != nil {
		t.Fatal(err)
	}
	source := &liveCommandSource{steeringStore: store}
	response, err := json.Marshal(map[string]any{"status": 200, "headers": map[string][]string{"X-Issued": {"tiny"}}, "body": []byte(`{}`), "body_bytes": 2})
	if err != nil {
		t.Fatal(err)
	}
	frame := &relaywire.Exchange{Invocation: "trial:segment", Class: "answered", Position: 1, Request: json.RawMessage(`{"method":"GET","target":"/prefix/segment/widgets","headers":{},"body":null}`), Response: response, Attribution: json.RawMessage(`{"closed":"completed"}`), Timing: json.RawMessage(`{"start":0,"end":1,"own":1}`)}
	if err := source.Observe(frame); err != nil {
		t.Fatal(err)
	}
	exchanges, refusals, order := source.steeringReports("segment")
	facts, err := steeringTrialFacts(steeringTrial{Snapshot: steering.TrialSnapshot{End: "result"}, Observations: agent.Observations{End: "result"}, Exchanges: exchanges, Refusals: refusals, ReportOrder: order}, nil, nil, nil, masker, trialArgumentMasker(t, masker))
	if err != nil {
		t.Fatal(err)
	}
	decision, err := steering.DecideTrial(facts)
	if err != nil {
		t.Fatal(err)
	}
	if len(decision.Events) != 1 || decision.Events[0].Row != "subject_credential_seen" || decision.Events[0].Call != nil {
		t.Fatalf("short lifetime credential event lost between store and decision: %+v", decision.Events)
	}
}
