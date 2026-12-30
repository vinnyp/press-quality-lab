package collect

import (
	"os"
	"strconv"
	"strings"
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/kitpath"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/rulebook"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"github.com/vinnyp/press-quality-lab/internal/throwaway"
)

func TestStatedRunbookSetupMatchesCollection(t *testing.T) {
	for _, kind := range []string{"once", "once_shared", "repeatable", "tool"} {
		t.Run(kind, func(t *testing.T) {
			data, err := os.ReadFile("../../" + kitpath.Current + "/cases/case-184/subject.json")
			if err != nil {
				t.Fatal(err)
			}
			value, ok := strictjson.Read(data, strictjson.Bounds{Bytes: len(data), Depth: 100, NumberChars: 4096, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("fixture")
			}
			sub := discoveryObject(value)
			live := discoveryObject(sub["live"])
			m := discoveryObject(live["mcp"])
			sub["runbooks"], live["sync"], m["output_budget"] = plan.Array{}, "none", "none"
			writer := discoveryObject(discoveryArray(live["commands"])[0])
			words := writer["words"]
			call := plan.Object{"words": words}
			if kind == "tool" {
				writer = discoveryObject(discoveryArray(m["tools"])[0])
				call = plan.Object{"tool": writer["name"], "arguments": plan.Object{}}
			}
			for _, v := range append(append(plan.Array{}, discoveryArray(live["commands"])...), discoveryArray(m["tools"])...) {
				entry := discoveryObject(v)
				entry["calls"], entry["cost_per_call"] = nil, "0"
			}
			if kind == "tool" {
				m["tools"] = plan.Array{writer}
				m["revision"] = "2024-11-05"
				m["calls_per_start"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("2")}
				writer["invalid_arguments"] = nil
			} else {
				live["mcp"] = "none"
				cmd := plan.DeclaredCommand(sub, discoveryArray(words))
				if kind != "once_shared" {
					cmd["byte_bound"], cmd["exit_codes"] = nil, nil
					writer["local_writes"] = true
				}
			}
			writer["remote_effect"], writer["remote_safe"], writer["cost_per_call"], writer["calls"] = "writes", true, "2", plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("3")}
			writer["needs_credential"] = false
			if strings.HasPrefix(kind, "once") {
				writer["remote_safe"] = "once"
			}
			check := func(dim string) plan.Object {
				return plan.Object{"dimension": dim, "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}, "expects_truncation": false}
			}
			live["runbooks"] = plan.Array{plan.Object{"name": "setup", "modes": plan.Array{"live"}, "steps": plan.Array{
				plan.Object{"name": "write", "call": call, "budget_seconds": strictjson.Number("30"), "checks": plan.Array{check("destructive-guard")}},
				plan.Object{"name": "read", "call": plan.Object{"words": plan.Array{"count"}}, "budget_seconds": strictjson.Number("30"), "checks": plan.Array{check("execution")}},
			}}}
			seedDir := "../../testdata/live-subject/assets/" + homeText(sub["seed"])
			snapshot, err := throwaway.SnapshotHomeStandalone(seedDir)
			if err != nil {
				t.Fatal(err)
			}
			seed := []plan.Entry{}
			for _, e := range snapshot.Entries {
				seed = append(seed, plan.Entry{Path: e.Path, Directory: e.Kind == "directory", Digest: e.Digest})
			}
			p, err := plan.Build(plan.Input{Seed: seed, SubjectDirectory: "../../testdata/live-subject/assets", Mode: plan.LiveMode, Subject: sub, Scopes: []rulebook.Scope{"conformance"}})
			if err != nil {
				t.Fatal(err)
			}
			if len(p.Runbooks) != 1 || len(p.Runbooks[0].Steps[0].Required) != 0 {
				t.Fatal("missing setup step")
			}
			doc, err := p.StatedPlan(plan.StatedInput{Request: "grade", Nonce: strings.Repeat("0", 32), BinaryDigest: strings.Repeat("0", 64), RelayDigest: strings.Repeat("0", 64)})
			if err != nil {
				t.Fatal(err)
			}
			stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "tool_call" || k["kind"] == "server_start" {
					r.Live.MCP = &observe.MCPFacts{Kind: "result", Content: []byte(`{}`), ListingObserved: true}
					for _, v := range discoveryArray(m["tools"]) {
						name := homeText(discoveryObject(v)["name"])
						r.Live.MCP.Names = append(r.Live.MCP.Names, name)
					}
				}
				return r
			}}
			if _, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir(), SeedDirectory: seedDir}); err != nil {
				t.Fatal(err)
			}
			runs := 0
			for i, k := range stub.keys {
				if stub.inputs[i].Stimulus == "refuse" || stub.inputs[i].Stimulus == "closed_port" || stub.inputs[i].Stimulus == "key_unset" || stub.inputs[i].Stimulus == "canary_bad_key" {
					continue
				}
				if kind == "tool" {
					if k["kind"] == "tool_call" && k["tool"] == writer["name"] {
						runs++
					}
				} else if k["words"] != nil && strictjson.EqualJSON(plan.DeclaredCommand(sub, discoveryArray(k["words"]))["words"], words) {
					runs++
				}
			}
			if runs == 0 {
				t.Fatal("writer never reached source")
			}
			starts := 0
			for _, k := range stub.keys {
				if k["kind"] == "server_start" {
					starts++
				}
			}
			extraCalls := 0
			if kind == "tool" {
				if starts != 2 {
					t.Fatalf("server starts=%d", starts)
				}
				extraCalls = starts * 2
				server := discoveryObject(doc["server_starts"])
				if server["count"] != strictjson.Number(strconv.Itoa(starts)) || server["max_calls"] != strictjson.Number(strconv.Itoa(extraCalls)) {
					t.Fatal(server)
				}
			}
			totals := discoveryObject(doc["totals"])
			if totals["calls"] != strictjson.Number(strconv.Itoa(runs*3+extraCalls)) || totals["cost"] != plan.DecimalProduct("2", runs*3+extraCalls) {
				t.Fatal(totals)
			}
			notice := false
			for _, n := range discoveryArray(doc["notices"]) {
				notice = notice || n == "remote_writes"
			}
			if !notice {
				t.Fatal("missing remote writes notice")
			}
			for _, v := range discoveryArray(doc["invocations"]) {
				row := discoveryObject(v)
				target := discoveryObject(row["target"])
				if kind == "tool" && target["tool"] == writer["name"] || kind != "tool" && strictjson.EqualJSON(target["words"], words) {
					if row["invocations"] != strictjson.Number(strconv.Itoa(runs)) {
						t.Fatalf("stated=%v collected=%d keys=%v", row, runs, stub.keys)
					}
					if row["max_calls_per_invocation"] != strictjson.Number("3") {
						t.Fatal(row)
					}
					if row["remote_write_runs"] != strictjson.Number(strconv.Itoa(runs)) || row["max_calls"] != strictjson.Number(strconv.Itoa(runs*3)) || row["max_cost"] != plan.DecimalProduct("2", runs*3) {
						t.Fatal(row)
					}
					return
				}
			}
			t.Fatal("missing invocation row")
		})
	}
}

func TestUncheckedToolWaitsForServerListing(t *testing.T) {
	p := u16aMixedPlan(t, plan.LiveMode)
	p.Checks = p.Checks[:2]
	p.Runbooks[0].Steps = p.Runbooks[0].Steps[:2]
	p.Runbooks[0].Steps[1].Required = nil
	stub := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
		if k["kind"] == "server_start" {
			r.Live.MCP = &observe.MCPFacts{Faulted: true}
		}
		return r
	}}
	got, err := CollectLive(p, stub, Options{RunDirectory: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || len(stub.keys) != 3 || stub.keys[2]["kind"] != "server_start" {
		t.Fatal("unchecked tool ran before listing", stub.keys)
	}
}
