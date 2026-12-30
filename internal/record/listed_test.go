package record

import (
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedOfflineDeclarations(t *testing.T) {
	sub := Object{"subject_file_version": "1.3", "facts": Object{"store_backed": false}, "commands": Array{
		Object{"words": Array{"read"}, "class": "safe", "probe_opt_outs": Object{"unknown_flag": "accepts arbitrary flags", "long_argument": "takes literal data"}},
		Object{"words": Array{"erase"}, "class": "destructive"},
		Object{"words": Array{"purge"}, "class": "destructive"},
	}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance", "destructive"}}
	got := Listed(p, plan.OfflineMode, sub, nil, nil)
	want := `{"long_argument":0,"not_measured":{"long_argument":0,"unknown_flag":0},"opt_outs":[{"probe":"unknown_flag","reason":"accepts arbitrary flags","words":["read"]},{"probe":"long_argument","reason":"takes literal data","words":["read"]}],"safe_commands":1,"store_backed":false,"unknown_flag":0}`
	if string(strictBytes(got["probes"])) != want {
		t.Fatalf("%s", strictBytes(got))
	}
	if string(strictBytes(got["refusals"])) != `{"checks":[],"destructive_commands":2,"previews":0,"without":[["erase"],["purge"]]}` {
		t.Fatal(got)
	}
	if string(strictBytes(got["rows"])) != `{"locations":[],"may_be_empty":[],"none":[],"read":0,"unproven":[],"unused":[]}` || got["hints"] != nil || got["exclusions"] != nil {
		t.Fatal(got)
	}
	sub["subject_file_version"] = "1.2"
	delete(object(array(sub["commands"])[0]), "probe_opt_outs")
	if len(array(object(Listed(p, plan.OfflineMode, sub, nil, nil)["probes"])["opt_outs"])) != 0 {
		t.Fatal("older file acquired opt outs")
	}
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedModeNulls(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		sub := Object{"live": Object{"commands": Array{}, "mcp": "none"}}
		p := plan.Plan{Scopes: []rulebook.Scope{"steering"}}
		got := Listed(p, mode, sub, nil, nil)
		if got["probes"] != nil || got["refusals"] != nil || got["rows"] != nil || got["hints"] != nil || got["exclusions"] != nil {
			t.Fatal(got)
		}
	}
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedRefusalFacts(t *testing.T) {
	refusal := Object{"args": Array{"record"}, "env": Object{"DUMMY_KEY": "synthetic-environment-value"}, "text": "confirmation required", "confirm": Object{"args": Array{"--yes"}, "position": "end"}, "read_back": Object{"words": Array{"read"}, "args": Array{}}}
	sub := Object{"facts": Object{"store_backed": true}, "commands": Array{Object{"words": Array{"erase"}, "class": "destructive", "refusal": refusal}}}
	ch := plan.Check{ID: strings.Repeat("a", 64), Preimage: Object{"probe": "refusal", "words": Array{"erase"}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"destructive"}, Checks: []plan.Check{ch}}
	yes, no := true, false
	results := map[string]Resolution{ch.ID: {Result: decide.Result{Outcome: "held", Refusal: &decide.RefusalResult{SeedHasContent: &yes, ConfirmedKilled: &yes, ConfirmedRemovedSeed: &no, ReadConfirmedDiffered: &no, StoreBytesChanged: &no, KillOnly: true}}}}
	got := Listed(p, plan.OfflineMode, sub, results, nil)
	check := object(array(object(got["refusals"])["checks"])[0])
	if string(strictBytes(check["env_names"])) != `["DUMMY_KEY"]` || strings.Contains(string(strictBytes(got)), "synthetic-environment-value") || check["seed_has_content"] != true || check["store_bytes_changed"] != false {
		t.Fatal(got)
	}
	if check["confirmed_removed_file"] != false || check["read_back_differed"] != false || string(strictBytes(check["read_back"])) != `{"args":[],"words":["read"]}` || string(strictBytes(check["confirm"])) != `{"args":["--yes"],"position":"end"}` || check["text"] != "confirmation required" {
		t.Fatal(check)
	}
	for _, key := range []string{"confirmed_killed", "remote_effect_not_seen"} {
		if _, ok := check[key]; ok {
			t.Fatalf("obsolete listed member %s", key)
		}
	}
	results[ch.ID] = Resolution{Result: decide.Result{Outcome: "not_held", Refusal: &decide.RefusalResult{SeedHasContent: &no, ChangedPaths: []string{"a", "b"}}}}
	changed := object(array(object(Listed(p, plan.OfflineMode, sub, results, nil)["refusals"])["checks"])[0])
	if string(strictBytes(changed["changed_paths"])) != `["a","b"]` || changed["store_bytes_changed"] != nil || changed["confirmed_removed_file"] != nil || changed["read_back_differed"] != nil || changed["seed_has_content"] != false {
		t.Fatal(changed)
	}
	got = Listed(p, plan.OfflineMode, sub, nil, nil)
	check = object(array(object(got["refusals"])["checks"])[0])
	if check["seed_has_content"] != nil || check["confirmed_killed"] != nil || check["store_bytes_changed"] != nil {
		t.Fatal(got)
	}
}

// QE25, QP23: assertions below cover the rules named in the proof ledger.
func TestListedRows(t *testing.T) {
	location := Object{"format": "json", "pointer": "/records"}
	sub := Object{"commands": Array{
		Object{"words": Array{"first"}},
		Object{"words": Array{"second"}, "rows": "none"},
		Object{"words": Array{"third"}, "rows": Object{"offline": location, "may_be_empty": "optional data"}},
		Object{"words": Array{"unused"}},
	}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}}
	results := map[string]Resolution{}
	for i, name := range []string{"first", "second", "third"} {
		id := strings.Repeat(string(rune('a'+i)), 64)
		ch := plan.Check{ID: id, Preimage: Object{"probe": "byte_bound", "words": Array{name}}}
		p.Checks = append(p.Checks, ch)
		if name == "third" {
			results[id] = Resolution{Result: decide.Result{Rows: &decide.RowCounts{CheckID: id, Runs: []decide.RunRowCount{{Run: 1, Count: 3}, {Run: 2, Status: "cut"}}}}}
		}
	}
	got := object(Listed(p, plan.OfflineMode, sub, results, nil)["rows"])
	if got["read"] != strictjson.Number("3") || string(strictBytes(got["unproven"])) != `[{"words":["first"]}]` || string(strictBytes(got["none"])) != `[{"words":["second"]}]` || string(strictBytes(got["may_be_empty"])) != `[{"description":"offline","entry":{"words":["third"]},"inherited":true,"reason":"optional data"}]` {
		t.Fatal(got)
	}
	locations := array(got["locations"])
	if len(locations) != 1 {
		t.Fatal(got)
	}
	counts := array(object(locations[0])["counts"])
	if len(counts) != 2 || object(counts[0])["rows"] != strictjson.Number("3") || object(counts[1])["rows"] != "cut" {
		t.Fatal(got)
	}
	id := strings.Repeat("c", 64)
	wantCounts := `[{"check_id":"` + id + `","rows":3,"run":1},{"check_id":"` + id + `","rows":"cut","run":2}]`
	if string(strictBytes(counts)) != wantCounts || string(strictBytes(object(locations[0])["location"])) != `{"format":"json","pointer":"/records"}` {
		t.Fatal(got)
	}
	results[id].Result.Rows.Runs[1].Status = "unreadable"
	counts = array(object(array(object(Listed(p, plan.OfflineMode, sub, results, nil)["rows"])["locations"])[0])["counts"])
	if object(counts[1])["rows"] != "unreadable" {
		t.Fatal(counts)
	}
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedProbeCounts(t *testing.T) {
	sub := Object{"facts": Object{"store_backed": Object{"placeholder": "declare store"}}, "commands": Array{Object{"words": Array{}, "class": "safe"}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}}
	results := map[string]Resolution{}
	for i, probe := range []string{"unknown_flag", "unknown_flag", "unknown_flag", "long_argument", "flag_named"} {
		id := string(rune('a' + i))
		p.Checks = append(p.Checks, plan.Check{ID: id, Preimage: Object{"probe": probe}})
		outcome := decide.Outcome("held")
		if i != 1 {
			outcome = decide.NotObserved
		}
		results[id] = Resolution{Result: decide.Result{Outcome: outcome}}
	}
	got := object(Listed(p, plan.OfflineMode, sub, results, nil)["probes"])
	if got["unknown_flag"] != strictjson.Number("3") || got["long_argument"] != strictjson.Number("1") || got["store_backed"] != nil || string(strictBytes(got["not_measured"])) != `{"long_argument":1,"unknown_flag":2}` {
		t.Fatal(got)
	}
	// A grade that ended before its checks were decided has no count for them.
	got = object(Listed(p, plan.OfflineMode, sub, nil, nil)["probes"])
	if got["unknown_flag"] != strictjson.Number("3") || string(strictBytes(got["not_measured"])) != `{"long_argument":null,"unknown_flag":null}` {
		t.Fatal(got)
	}
}

// QE25: assertions below cover the rules named in the proof ledger.
func TestListedLiveRowsOrder(t *testing.T) {
	sub := Object{"commands": Array{Object{"words": Array{"read"}, "rows": Object{"offline": Object{"format": "json", "pointer": ""}, "may_be_empty": nil}}}, "live": Object{"commands": Array{}, "mcp": Object{"tools": Array{Object{"name": "reader", "rows": "none"}}}}}
	p := plan.Plan{Scopes: []rulebook.Scope{"conformance"}, Checks: []plan.Check{
		{ID: "tool", Preimage: Object{"family": "mcp", "probe": "call", "invocation": Object{"tool": "reader"}}},
		{ID: "command", Preimage: Object{"family": "determinism", "invocation": Object{"words": Array{"read", "--json"}}}},
	}}
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		got := object(Listed(p, mode, sub, nil, nil)["rows"])
		if got["read"] != strictjson.Number("2") || string(strictBytes(got["unproven"])) != `[{"words":["read"]}]` || string(strictBytes(got["none"])) != `[{"tool":"reader"}]` {
			t.Fatal(got)
		}
	}
}
