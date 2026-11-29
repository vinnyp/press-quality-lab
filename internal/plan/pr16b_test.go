package plan

import (
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

func TestWritingSafeCommandHasNoStoreKey(t *testing.T) {
	// QP6: safe commands with writes true are outside the store probe.
	for _, writes := range []bool{false, true} {
		s := Object{"commands": Array{Object{"words": Array{"read"}, "class": "safe", "writes": writes}}}
		p, err := Build(Input{Subject: s, Scopes: []rulebook.Scope{rulebook.ConformanceScope}})
		if err != nil {
			t.Fatal(err)
		}
		found := false
		for _, ch := range p.Checks {
			if ch.Preimage["probe"] == "store_unchanged" {
				for _, k := range ch.Keys {
					if len(arr(k["words"])) == 1 {
						found = true
					}
				}
			}
		}
		if found == writes {
			t.Fatalf("writes=%t store key=%t", writes, found)
		}
	}
}
