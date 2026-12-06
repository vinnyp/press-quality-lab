package main

import (
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"strings"
	"testing"
)

func TestCanaryMissingReplacement(t *testing.T) {
	for _, row := range []struct {
		name  string
		input observe.LiveInput
	}{
		{"Canary", observe.LiveInput{Credentials: "canary"}},
		{"Bad", observe.LiveInput{Credentials: "supplied", Stimulus: "canary_bad_key"}},
		{"Closed", observe.LiveInput{Credentials: "supplied", Stimulus: "closed_port"}},
	} {
		t.Run(row.name, func(t *testing.T) {
			config := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SUPPLIED", Secret: true, Values: []string{"original"}}, {Env: "PART", Values: []string{"part"}}}}
			values := liveCredentialValues(config, row.input)
			if values["SUPPLIED"] == "original" {
				t.Fatal("real value placed without replacement")
			}
			if values["PART"] != "part" {
				t.Fatal("not secret value lost")
			}
			source := &liveCommandSource{config: config}
			if _, err := source.Invoke(observe.Key{"computation": plan.Array{"synthetic"}}, observe.Spec{}, row.input); err == nil || err.Error() != "missing replacement credential for SUPPLIED" {
				t.Fatalf("missing replacement error: %v", err)
			}
			config.Credentials[0].BadValues = []string{"replacement"}
			config.Credentials[0].ClosedValue = "closed"
			if err := validateLiveCredentialValues(config, row.input); err != nil {
				t.Fatalf("valid replacement refused: %v", err)
			}
			want := "replacement"
			if row.input.Stimulus == "closed_port" {
				want = "closed"
			}
			if got := liveCredentialValues(config, row.input)["SUPPLIED"]; got != want {
				t.Fatalf("replacement %q", got)
			}
			config.Credentials[0].BadValues = []string{""}
			config.Credentials[0].ClosedValue = ""
			if err := validateLiveCredentialValues(config, row.input); err == nil {
				t.Fatal("empty replacement accepted")
			}
		})
	}
}

func TestMCPShutdownStreamsLearn(t *testing.T) {
	for _, place := range []string{"Stdout", "Stderr"} {
		t.Run(place, func(t *testing.T) {
			masker := livemask.New(nil, nil)
			store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: masker})
			if err != nil {
				t.Fatal(err)
			}
			// The encoded spelling alone has no recognizable shape, so only learning
			// from the shutdown stream can mask it later.
			raw := "AKIA" + strings.Repeat("0", 16)
			stream := mcp.Stream{Bytes: []byte(raw)}
			client := &mcp.Client{}
			if place == "Stdout" {
				client.StdoutRemainder = []mcp.Stream{stream}
			} else {
				client.StderrStarts = []mcp.Stream{stream}
			}
			source := &liveCommandSource{store: store, mcpSessions: map[string]*liveMCPSession{"one": {client: client, lastFacts: &observe.LiveFacts{}}}}
			if err = source.CloseMCP(); err != nil {
				t.Fatal(err)
			}
			encoded := "414b4941" + strings.Repeat("30", 16)
			if got := masker.Live(encoded); got != strings.Repeat("*", len(encoded)) {
				t.Fatalf("shutdown text not learned: %q", got)
			}
		})
	}
}
