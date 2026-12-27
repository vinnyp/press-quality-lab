package record

import (
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"testing"
)

// QE25, QP23: each governing description with a reason is named, inherited or its own.
func TestListedDescriptionNames(t *testing.T) {
	sub := Object{"commands": Array{Object{"words": Array{"read"}, "rows": Object{"live": Object{"format": "json", "pointer": "/items"}, "store": Object{"format": "json", "pointer": "", "single_record": true, "may_be_empty": "missing locally"}, "may_be_empty": "empty account"}}}, "live": Object{"sync": "none", "commands": Array{}, "mcp": "none"}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}, Checks: []plan.Check{
		{ID: "b", Preimage: Object{"family": "source_label", "probe": "store", "invocation": Object{"words": Array{"read"}}}},
		{ID: "a", Preimage: Object{"family": "determinism", "invocation": Object{"words": Array{"read"}}}},
	}}
	rows := object(Listed(p, plan.LiveMode, sub, nil, nil)["rows"])
	want := `[{"description":"live","entry":{"words":["read"]},"inherited":true,"reason":"empty account"},{"description":"store","entry":{"words":["read"]},"inherited":false,"reason":"missing locally"}]`
	if string(strictBytes(rows["may_be_empty"])) != want {
		t.Fatalf("%s", strictBytes(rows))
	}
	if string(strictBytes(rows["unused"])) != `[]` {
		t.Fatal(rows)
	}
	p.Checks = p.Checks[1:]
	rows = object(Listed(p, plan.LiveMode, sub, nil, nil)["rows"])
	if string(strictBytes(rows["unused"])) != `[{"entry":{"words":["read"]},"reason":"no_sync"}]` {
		t.Fatal(rows)
	}
}

// QE25: a preview is counted and named, and empty lists are present.
func TestListedPreviewAndEmptyLists(t *testing.T) {
	sub := Object{"commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": Object{"preview": "would remove", "args": Array{}, "confirm": Object{}, "env": Object{}}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{{ID: "a", Preimage: Object{"probe": "refusal", "words": Array{"erase"}}}}}
	listed := Listed(p, plan.OfflineMode, sub, nil, nil)
	refusal := object(listed["refusals"])
	check := object(array(refusal["checks"])[0])
	if refusal["previews"] != listedNumber(1) || check["kind"] != "preview" || check["text"] != "would remove" {
		t.Fatal(listed)
	}
	if string(strictBytes(listed["stdin"])) != `[]` {
		t.Fatal(listed)
	}
	replay := Listed(plan.Plan{}, plan.ReplayMode, Object{}, nil, nil)
	if string(strictBytes(replay["masks"])) != `{"guarded":[],"marked":[]}` {
		t.Fatal(replay)
	}
}
