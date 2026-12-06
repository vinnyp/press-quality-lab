package main

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"testing"
)

func TestMCPLeakAnswer(t *testing.T) {
	a := mcp.Answer{Result: []byte(`{"opaque":"supplied"}`), Stdout: []byte("notification supplied"), StdoutCut: true}
	r := mcpObserved(a)
	for _, place := range []string{"mcp_result", "mcp_raw"} {
		found := false
		for _, text := range r.Live.LeakTexts {
			if text.Place == place && bytes.Contains(text.Bytes, []byte("supplied")) {
				found = true
				if place == "mcp_raw" && !text.Cut {
					t.Fatal("cut lost")
				}
			}
		}
		if !found {
			t.Errorf("missing %s", place)
		}
	}
}

func TestMCPLeakResults(t *testing.T) {
	r := mcpObserved(mcp.Answer{Results: []mcp.Stream{{Bytes: []byte("first")}, {Bytes: []byte("last"), Cut: true}}})
	var results []observe.LeakText
	for _, text := range r.Live.LeakTexts {
		if text.Place == "mcp_result" {
			results = append(results, text)
		}
	}
	if len(results) != 2 || string(results[0].Bytes) != "first" || string(results[1].Bytes) != "last" || !results[1].Cut {
		t.Fatalf("results %+v", results)
	}
}

func TestMCPLeakStarts(t *testing.T) {
	store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
	if err != nil {
		t.Fatal(err)
	}
	c := &mcp.Client{StdoutRemainder: []mcp.Stream{{Bytes: []byte("opening_tail")}}, StderrStarts: []mcp.Stream{{Bytes: []byte("first")}, {Bytes: []byte("last"), Cut: true}}}
	facts := &observe.LiveFacts{}
	session := &liveMCPSession{client: c, lastFacts: facts, remainders: 1}
	source := &liveCommandSource{store: store, keyLeaks: newKeyLeakCollector(relaywire.Config{}, nil), mcpSessions: map[string]*liveMCPSession{"session": session}}
	if err = source.CloseMCP(); err != nil {
		t.Fatal(err)
	}
	if len(facts.LeakTexts) != 3 || facts.LeakTexts[0].Place != "mcp_stderr" || string(facts.LeakTexts[0].Bytes) != "first" || string(facts.LeakTexts[1].Bytes) != "last" || !facts.LeakTexts[1].Cut || facts.LeakTexts[2].Place != "mcp_raw" {
		t.Fatalf("streams %+v", facts.LeakTexts)
	}
	if !source.keyLeaks.result().ScanBound {
		t.Fatal("stderr cut lost")
	}
	if err = source.CloseMCP(); err != nil {
		t.Fatal(err)
	}
	if len(facts.LeakTexts) != 3 {
		t.Fatal("start scanned twice")
	}
}
