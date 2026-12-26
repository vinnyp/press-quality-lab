package main

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/relaywire"
)

func TestKeyLeakJSONResolvedRed(t *testing.T) {
	const value = "synthetic&secret"
	for _, raw := range []string{`synthetic\u0026secret`, `synthetic\\u0026secret`} {
		cfg := relaywire.Config{Credentials: []relaywire.Credential{{Env: "SYNTHETIC_KEY", Secret: true, Values: []string{value}}}}
		m := livemask.New([]livemask.Credential{{Value: value, Secret: true}}, nil)
		collector := newKeyLeakCollector(cfg, m.Subset([]string{value}))
		collector.text("stdout", []byte(raw), false, true)
		facts := collector.result()
		if !facts.Found || len(facts.Leaks) != 1 {
			t.Fatalf("leak facts: %+v", facts)
		}
		result := decide.Resolve(plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "key_leak", "probe": nil, "earlier": plan.Array{}, "expected": nil}}, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, KeyLeak: &facts})
		if result.Fault != nil || result.Outcome != "not_held" {
			t.Fatalf("decision: %+v", result)
		}
	}
}
