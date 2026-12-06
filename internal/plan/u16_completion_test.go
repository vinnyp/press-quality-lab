package plan

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/rulebook"
)

func TestU16PlaceholderSyncStoreSource(t *testing.T) {
	s := Object{"commands": Array{Object{"words": Array{"second"}}, Object{"words": Array{"first"}}}, "live": Object{"sync": Object{"placeholder": "Supply sync."}, "commands": Array{Object{"words": Array{"second"}, "remote_effect": "none", "calls": Object{}, "prints_source": true, "network_down": "store"}, Object{"words": Array{"first"}, "remote_effect": "none", "calls": Object{}, "prints_source": true, "network_down": "store"}}}}
	b := liveBuilder{in: Input{Subject: s, Mode: LiveMode, Scopes: []rulebook.Scope{rulebook.ConformanceScope}}, live: obj(s["live"])}
	b.sync()
	var words []string
	for _, ch := range b.p.Checks {
		if ch.Preimage["family"] == "source_label" {
			words = append(words, text(arr(obj(ch.Preimage["invocation"])["words"])[0]))
		}
	}
	if len(words) != 2 || words[0] != "second" || words[1] != "first" {
		t.Fatalf("store source placement %v", words)
	}
}
