package main

import (
	"encoding/base64"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"testing"
)

func TestShortBasicUserNotLearned(t *testing.T) {
	supplied := base64.StdEncoding.EncodeToString([]byte("api:long-supplied-value"))
	credentials := []relaywire.Credential{{Env: "SYNTH_SECRET", Location: "header", Name: "Authorization", Scheme: "Basic", Secret: true}, {Env: "SYNTH_USER", PartOf: "SYNTH_SECRET", Location: "header", Name: "Authorization", Scheme: "Basic"}}
	m := livemask.New(nil, nil)
	m.LearnHeader(livemask.Header{Name: "Authorization", Value: "Basic " + supplied}, liveRequestPolicy(credentials))
	if got := m.Live("/api/items"); got != "/api/items" {
		t.Fatalf("short user masked path: %q", got)
	}
	if got := m.Live(supplied); got == supplied {
		t.Fatal("Basic spelling unmasked")
	}
}
