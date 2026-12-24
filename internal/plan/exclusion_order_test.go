package plan

import (
	"reflect"
	"testing"
)

func TestExcludedChecksKeepPlacementOrder(t *testing.T) {
	for _, mode := range []Mode{LiveMode, ReplayMode} {
		in := liveFixture(t, "case-184")
		in.Mode = mode
		live := obj(in.Subject["live"])
		live["runbooks"], in.Subject["runbooks"] = Array{}, Array{}
		live["sync"], live["mcp"] = "none", "none"
		c := obj(arr(live["commands"])[0])
		c["remote_effect"], c["local_writes"], c["network_down"] = "none", false, "error"
		c["calls"] = Object{"min": number(1), "max": number(1)}
		c["needs_credential"], c["source_label"] = true, true
		words := arr(c["words"])
		// Keep the matching offline command eligible for each basic family.
		declared := DeclaredCommand(in.Subject, words)
		declared["class"], declared["writes"] = "safe", false
		declared["byte_bound"], declared["exit_codes"] = number(65536), Array{number(0)}
		c["must_not_run"] = "requires another input"
		p := mustLive(t, in)
		if len(p.Exclusions) != 1 {
			t.Fatal(p.Exclusions)
		}
		got := [][2]string{}
		for _, ch := range p.Exclusions[0].Checks {
			got = append(got, [2]string{text(ch.Preimage["family"]), text(ch.Preimage["probe"])})
		}
		want := [][2]string{{"byte_bound", ""}, {"exit_codes", ""}, {"store_unchanged", ""}, {"determinism", ""}, {"source_label", "remote"}, {"error_path", "key_unset"}, {"error_path", "canary_bad_key"}, {"error_path", "injected_429"}, {"error_path", "injected_5xx"}, {"error_path", "closed_port"}}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("%s removed checks: %v", mode, got)
		}
	}
}
