package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
	"os"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL52: an excluded list removes enumeration in live and replay.
func TestExcludedSyncEnumerationNeverRuns(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		sub := plan.Object{"declared_count": strictjson.Number("0"), "runbooks": plan.Array{}, "commands": plan.Array{plan.Object{"words": plan.Array{"sync"}, "class": "safe", "writes": true}, plan.Object{"words": plan.Array{"list"}, "class": "safe", "writes": false}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}, "must_not_run": "requires input"}}}}
		pre := plan.Object{"family": "sync", "probe": "run", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"command": plan.Array{"sync"}, "requests": "not_pinned", "enumeration": plan.Object{"request": plan.Object{"method": "GET", "path": "items"}, "max_pages": strictjson.Number("1")}}}
		ch := plan.Check{ID: "sync", Mode: mode, Subject: sub, Preimage: pre, Keys: []plan.Object{plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)}}
		stub := &liveStub{t: t}
		discovery := plan.Check{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "expected": nil, "earlier": plan.Array{}}}
		checks, err := CollectLive(plan.Plan{Checks: []plan.Check{discovery, ch}}, stub, Options{RunDirectory: t.TempDir()})
		if err != nil {
			t.Fatal(err)
		}
		if len(checks) != 2 || len(stub.keys) != 2 || stub.keys[1]["kind"] == "enumeration" {
			t.Fatalf("unexpected runs: %v", stub.keys)
		}
	}
}
func TestGapNeedsNoInvocation(t *testing.T) {
	ch := plan.Check{ID: "gap", Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "exclusion", "probe": "gap", "dimension": "bounding"}}
	stub := &liveStub{t: t}
	got, err := CollectLive(plan.Plan{Checks: []plan.Check{ch}}, stub, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 1 || len(stub.keys) != 0 || got[0].Result.Cause != "no_credit_left" {
		t.Fatal(got, stub.keys)
	}
}

// QL67: excluded entries never run while help and listings remain.
func TestExcludedEntriesNeverReachSource(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		data, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-184/subject.json")
		if err != nil {
			t.Fatal(err)
		}
		value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 100, NumberChars: 4096, ExponentDigits: 4}, nil)
		if !ok {
			t.Fatal("fixture JSON")
		}
		sub := discoveryObject(value)
		live := discoveryObject(sub["live"])
		mcp := discoveryObject(live["mcp"])
		command := discoveryObject(discoveryArray(live["commands"])[0])
		command["must_not_run"] = "requires input"
		tool := discoveryObject(discoveryArray(mcp["tools"])[0])
		tool["must_not_run"] = "requires input"
		snapshot, err := throwaway.SnapshotHomeStandalone("../../testdata/live-subject/assets/" + homeText(sub["seed"]))
		if err != nil {
			t.Fatal(err)
		}
		seed := []plan.Entry{}
		for _, e := range snapshot.Entries {
			seed = append(seed, plan.Entry{Path: e.Path, Directory: e.Kind == "directory", Digest: e.Digest})
		}
		p, err := plan.Build(plan.Input{Seed: seed, SubjectDirectory: "../../testdata/live-subject/assets", Mode: mode, Subject: sub, Scopes: []rulebook.Scope{"conformance"}})
		if err != nil {
			t.Fatal(err)
		}
		stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
			if k["kind"] == "server_start" || k["kind"] == "tool_call" {
				r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte(`{}`), ListingObserved: true}
				for _, v := range discoveryArray(mcp["tools"]) {
					name := homeText(discoveryObject(v)["name"])
					r.Live.MCP.Names = append(r.Live.MCP.Names, name)
					r.Live.MCP.KeepToolHints(name, plan.Object{})
				}
			}
			return r
		}}
		got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir(), SeedDirectory: "../../testdata/live-subject/assets/" + homeText(sub["seed"])})
		if err != nil {
			t.Fatal(err)
		}
		helped := false
		listed := false
		for _, k := range stub.keys {
			if k["family"] == "discovery" {
				helped = true
				continue
			}
			if k["kind"] == "server_start" {
				listed = true
			}
			if k["tool"] == tool["name"] {
				t.Fatal("excluded tool reached source", k)
			}
			if k["words"] != nil && strictjson.EqualJSON(plan.DeclaredCommand(sub, discoveryArray(k["words"]))["words"], command["words"]) {
				t.Fatal("excluded command reached source", k)
			}
			if k["kind"] == "enumeration" {
				t.Fatal("excluded list still enumerated")
			}
		}
		if !helped || !listed || len(got) != len(p.Checks) {
			t.Fatalf("help=%v listing=%v checks=%d", helped, listed, len(got))
		}
	}
}
