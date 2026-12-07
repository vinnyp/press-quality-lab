package main

import (
	"github.com/vinnyp/press-quality-lab/internal/livecapture"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
	"github.com/vinnyp/press-quality-lab/internal/unconfined"
	"testing"
)

func TestU19hCLIUnattributed(t *testing.T) {
	for _, rule := range []string{"QL29", "QL34"} {
		t.Run(rule, func(t *testing.T) {
			store, err := livecapture.NewRelayStore(livecapture.RelayStoreConfig{Masker: livemask.New(nil, nil)})
			if err != nil {
				t.Fatal(err)
			}
			s := &liveCommandSource{store: store, exchanges: map[string][]observe.Exchange{}}
			f := &relaywire.Refusal{Record: learnedJSON(t, map[string]any{"rule": rule, "invocation": "", "running": []string{"cli"}, "status": 409, "request": map[string]any{"method": "GET", "target": "/unknown", "headers": map[string][]string{}, "body": []byte{}}})}
			if err := s.Observe(f); err != nil {
				t.Fatal(err)
			}
			if err := s.Refusal(f, unconfined.RelayRefusalContext{}); err != nil {
				t.Fatal(err)
			}
			var got, other observe.LiveFacts
			s.applyRelayInputs(&got, "cli")
			s.applyRelayInputs(&other, "other")
			if !got.Unattributed || other.Unattributed {
				t.Fatalf("CLI attribution lost: running=%v other=%v", got.Unattributed, other.Unattributed)
			}
		})
	}
}

func TestU19hUnattributedLocations(t *testing.T) {
	const supplied = "synthetic_supplied_value"
	const bad = "synthetic_canary_value"
	for _, row := range []struct{ name, location, field, text string }{
		{"Header", "header", "header:x-supplied", supplied},
		{"Query", "query", "target", "/unknown?X-Supplied=" + supplied},
		{"Cookie", "cookie", "header:cookie", "X-Supplied=" + supplied},
	} {
		t.Run(row.name, func(t *testing.T) {
			c := relaywire.Credential{Env: "SUPPLIED", Secret: true, Location: row.location, Name: "X-Supplied", Values: []string{supplied}, BadValues: []string{bad}}
			locations := liveRequestLocations([]relaywire.Credential{c}, func(string, string) string { return "" })
			scan := livemask.New([]livemask.Credential{{Value: supplied, Secret: true}}, nil)
			if scan.ScanValuesOutsideText(row.text, locations("", row.field, row.text)) {
				t.Fatal("declared location scanned as leak")
			}
			if !scan.ScanValuesOutsideText(supplied, locations("", "body", supplied)) {
				t.Fatal("outside location exempted")
			}
		})
	}
}
