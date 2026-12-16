package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestSteeringRefusalUsesTrialStore(t *testing.T) {
	newStore := func() *livecapture.RelayStore {
		t.Helper()
		store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil), DisableSetBound: true, SteeringTransient: true})
		if err != nil {
			t.Fatal(err)
		}
		return store
	}
	source := &liveCommandSource{store: newStore(), steeringStore: newStore()}
	frame := &relaywire.Refusal{Record: []byte(`{"rule":"LS25","invocation":"trial:16","status":409,"request":{"method":"GET","target":"/prefix/segment/api/widgets","headers":{},"body":""}}`)}
	if err := source.Observe(frame); err != nil {
		t.Fatal(err)
	}
	if err := source.Refusal(frame, livecapture.RelayRefusalContext{Key: []byte(`{"kind":"server_start","family":"mcp","runbook":null,"occurrence":1}`)}); err != nil {
		t.Fatalf("record trial refusal: %v", err)
	}
	trial, err := source.steeringStore.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	conformance, err := source.store.Finalize()
	if err != nil {
		t.Fatal(err)
	}
	if trial.RefusalsCount != 1 || len(trial.Refusals) != 1 || conformance.RefusalsCount != 0 || len(conformance.Refusals) != 0 || len(source.steeringRefusals) != 1 {
		t.Fatalf("refusal counts: trial=%d/%d conformance=%d/%d observations=%d", trial.RefusalsCount, len(trial.Refusals), conformance.RefusalsCount, len(conformance.Refusals), len(source.steeringRefusals))
	}
}
