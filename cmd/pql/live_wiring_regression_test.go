package main

import (
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"testing"
	"time"
)

func TestLiveIdentityDispatchDoesNotBlock(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, identity: make(chan *relaywire.EngineResult, 1)}
	if err = s.Observe(&relaywire.EngineResult{ID: "identity", Handled: true}); err != nil {
		t.Fatal(err)
	}
	done := make(chan error, 1)
	go func() { done <- s.Observe(&relaywire.EngineResult{ID: "identity", Handled: true}) }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		<-s.identity
		if err := <-done; err != nil {
			t.Fatal(err)
		}
		t.Fatal("duplicate identity result blocked dispatch")
	}
	if got := <-s.identity; got.ID != "identity" || !got.Handled {
		t.Fatal(got)
	}
}
func TestLiveIdentityDispatchSelectsID(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	s := &liveCommandSource{store: store, identity: make(chan *relaywire.EngineResult, 1)}
	if err = s.Observe(&relaywire.EngineResult{ID: "other"}); err != nil {
		t.Fatal(err)
	}
	select {
	case got := <-s.identity:
		t.Fatalf("unrelated result %q", got.ID)
	default:
	}
}
