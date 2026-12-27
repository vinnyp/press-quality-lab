package record

import (
	"bytes"
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"testing"
)

// QE25: assertions below cover the rules named in the proof ledger.
func TestLiveHintFacts(t *testing.T) {
	tool := Object{"name": "erase", "remote_effect": "writes", "destructive": true}
	sub := Object{"live": Object{"commands": Array{}, "mcp": Object{"tools": Array{tool}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: sub, Preimage: Object{"family": "mcp", "probe": "hints"}}
	m := &observe.MCPFacts{Kind: "result", ListingObserved: true, Hints: []observe.ToolHints{{Name: "erase", ReadOnly: false, Destructive: true}, {Name: "erase", ReadOnly: true, Destructive: false}}}
	p := plan.Plan{Checks: []plan.Check{ch}}
	got := LiveListed(p, []observe.Invocation{{Key: observe.Key{"kind": "server_start", "family": "mcp", "occurrence": strictjson.Number("1")}, Run: observe.Run{Live: &observe.LiveFacts{MCP: m}}}})
	if string(strictBytes(got["hints"])) != `{"destructive_compared":1,"tools":[{"contradicts":true,"destructive":true,"destructive_hint":true,"read_only_hint":false,"remote_effect":"writes","tool":"erase"}],"writers_compared":1}` {
		t.Fatalf("hints: %s", strictBytes(got["hints"]))
	}
	key := observe.Key{"kind": "server_start", "family": "mcp", "occurrence": strictjson.Number("1")}
	bare := observe.Invocation{Key: key, Run: observe.Run{Live: &observe.LiveFacts{MCP: &observe.MCPFacts{Kind: "result"}}}}
	shared := LiveListed(p, []observe.Invocation{bare, {Key: key, Run: observe.Run{Live: &observe.LiveFacts{MCP: m}}}})
	if !reflect.DeepEqual(shared["hints"], got["hints"]) {
		t.Fatalf("hints after a start without its listing: %s", strictBytes(shared["hints"]))
	}
	if LiveListed(p, []observe.Invocation{bare})["hints"] != nil {
		t.Fatal("a start with no listing reported hints")
	}
	m.Hints = nil
	got = LiveListed(p, []observe.Invocation{{Key: observe.Key{"kind": "server_start", "family": "mcp", "occurrence": strictjson.Number("1")}, Run: observe.Run{Live: &observe.LiveFacts{MCP: m}}}})
	if !reflect.DeepEqual(object(got["hints"])["tools"], Array{}) {
		t.Fatal(got)
	}
	if LiveListed(p, nil)["hints"] != nil {
		t.Fatal("unrun listing reported hints")
	}
}

func strictBytes(v any) []byte { return bytes.TrimSpace(strictjson.Write(v)) }

// QE25: assertions below cover the rules named in the proof ledger.
func TestLiveExclusionFacts(t *testing.T) {
	sub := Object{"commands": Array{Object{"words": Array{"read"}}}, "live": Object{"commands": Array{Object{"words": Array{"read"}, "must_not_run": "requires input"}}, "mcp": Object{"tools": Array{Object{"name": "erase", "destructive": true}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: sub, Preimage: Object{"family": "exclusion", "dimension": "bounding"}}
	removed := plan.Check{Preimage: Object{"family": "byte_bound", "probe": nil, "dimension": "bounding"}}
	p := plan.Plan{Checks: []plan.Check{ch}, Exclusions: []plan.Exclusion{{Entry: Object{"words": Array{"read"}}, Reason: "requires input", Checks: []plan.Check{removed}, Runbooks: Array{"book"}}}}
	got := LiveListed(p, []observe.Invocation{{Key: observe.Key{"family": "discovery", "words": Array{"read", "--help"}}}})
	want := `{"declared":2,"destructive_tools":["erase"],"entries":[{"checks":[{"dimension":"bounding","family":"byte_bound","probe":null}],"entry":{"words":["read"]},"reason":"requires input","runbooks":["book"]}],"gaps":["bounding"],"ran":0}`
	if string(strictBytes(got["exclusions"])) != want {
		t.Fatalf("%s", strictBytes(got["exclusions"]))
	}
}

// QE24: assertions below cover the rules named in the proof ledger.
// QL40: listing and gap causes name their prescribed next actions.
func TestLiveNewCauseActions(t *testing.T) {
	for _, row := range []struct{ cause, reason, action string }{
		{"listing_incomplete", "precondition_unmet", "Fix the server's tool listing."},
		{"recorded_body_broken", "input_missing", "A mask broke the JSON of a recorded response this check depends on. Record again with this version, or grade live."},
		{"no_credit_left", "input_missing", "Every crediting check on this dimension needed a command or tool that must not run live. Add a crediting check that runs another one."},
	} {
		cause := row.cause
		cell := LiveAction{Reason: row.reason, Action: row.action}

		r := Resolution{Result: decide.Result{Outcome: decide.NotObserved, Reason: decide.Reason(cell.Reason), Cause: cause}}
		actions, _, _ := Interim(nil, Object{"checks": Array{Object{"id": "check", "reason": cell.Reason}}}, nil, ActionContext{LiveResults: map[string]Resolution{"check": r}})
		if len(actions) != 1 || object(actions[0])["cause"] != cause || object(actions[0])["action"] != cell.Action {
			t.Fatal(actions)
		}
	}
}
