package record

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

// QE25 lists a remote refusal's declarations despite making no invocation.
func TestSeededRemoteRefusalListed(t *testing.T) {
	declaration := Object{"args": Array{"item"}, "env": Object{}, "text": "confirm deletion", "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "read_back": nil}
	sub := Object{"commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": declaration}}}
	ch := plan.Check{ID: "remote_refusal", Preimage: Object{"probe": "refusal", "words": Array{"erase"}}, Remote: plan.CallMark{LeftOut: true}}
	p := plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{ch}}
	p.Checks[0].Remote.LeftOut = false
	control := Listed(p, plan.OfflineMode, sub, nil, nil)
	if rows := array(object(control["refusals"])["checks"]); len(rows) != 1 || object(rows[0])["check_id"] != "remote_refusal" {
		t.Fatalf("local refusal control: %+v", control)
	}
	p.Checks[0].Remote.LeftOut = true
	got := Listed(p, plan.OfflineMode, sub, nil, nil)
	rows, present := object(got["refusals"])["checks"].(Array)
	if !present {
		t.Fatalf("refusal checks array absent: %+v", got)
	}
	if len(rows) != 1 {
		t.Fatalf("QE25 remote refusal listing: checks=%d", len(rows))
	}
	row := object(rows[0])
	if row["check_id"] != "remote_refusal" || row["text"] != "confirm deletion" {
		t.Fatalf("declarations: %+v", row)
	}
	for _, field := range []string{"store_bytes_changed", "confirmed_removed_file", "read_back_differed"} {
		if value, present := row[field]; !present || value != nil {
			t.Fatalf("unrun fact %s: %+v", field, row)
		}
	}
}
