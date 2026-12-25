package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"reflect"
	"strings"
	"testing"
)

func TestSyncEnumerationPlaceholder(t *testing.T) {
	s := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}}}, "live": plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}}, plan.Object{"words": plan.Array{"list"}}}, "sync": plan.Object{"command": plan.Array{"sync"}, "list": plan.Object{"words": plan.Array{"list"}}}}}
	ch := plan.Check{Mode: plan.LiveMode, Subject: s, Preimage: plan.Object{"family": "sync", "probe": "run", "expected": nil, "earlier": plan.Array{}}}
	e := decide.Evidence{Discovery: &decide.Discovery{}}
	if !syncEnumerationRunnable(ch, observe.Controls{}, e) {
		t.Fatal("positive control refused")
	}
	discoveryObject(discoveryArray(discoveryObject(s["live"])["commands"])[1])["calls"] = plan.Object{"placeholder": "Supply the calls."}
	if syncEnumerationRunnable(ch, observe.Controls{}, e) {
		t.Fatal("enumeration would run with a placeholder list")
	}
}

func TestSyncHomeDoesNotReuseRunbook(t *testing.T) {
	source := newHomeSource(plan.Plan{}, nil, Options{RunDirectory: t.TempDir()})
	defer func() {
		if err := source.close(); err != nil {
			t.Error(err)
		}
	}()
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{}}, Preimage: plan.Object{"family": "sync", "probe": "run"}}
	first, err := source.prepare(ch, observe.Key(plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	second, err := source.prepare(ch, observe.Key(plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)), observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if first.HomePath != second.HomePath {
		t.Fatal("sync and list did not share a home")
	}
	ch.Preimage = plan.Object{"family": nil, "probe": nil, "invocation": plan.Object{"words": plan.Array{"list"}}}
	book, err := source.prepare(ch, observe.Key{"runbook": "sync", "words": plan.Array{"list"}}, observe.Spec{}, "")
	if err != nil {
		t.Fatal(err)
	}
	if book.HomePath == first.HomePath {
		t.Fatal("authored runbook reused the generated sync home")
	}
}

func TestSyncStoreSequence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			params := plan.Object{"command": plan.Array{"sync"}, "requests": "not_pinned", "records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"list"}, "store_only_args": plan.Array{"--store"}, "key": "/*"}, "search": plan.Object{"words": plan.Array{"search"}, "store_only_args": plan.Array{"--store"}, "query": plan.Object{"flag": "--query"}, "field": "/name", "key": "/*"}, "count": plan.Object{"words": plan.Array{"count"}, "pointer": ""}}
			params["enumeration"] = plan.Object{"request": plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}, "paging": plan.Object{"link": "/next"}, "end_marker": nil, "max_pages": strictjson.Number("2"), "seed_has_no_cursor": true}

			commands := plan.Array{}
			live := plan.Array{}
			for _, w := range []string{"sync", "list", "search", "count"} {
				commands = append(commands, plan.Object{"words": plan.Array{w}, "class": "safe", "writes": false})
				live = append(live, plan.Object{"words": plan.Array{w}, "remote_effect": "none"})
			}
			sub := plan.Object{"commands": commands, "runbooks": plan.Array{}, "live": plan.Object{"origin": "https://upstream.invalid", "base_path": "/api", "commands": live, "sync": params}}
			checks := []plan.Check{{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "expected": nil, "earlier": plan.Array{}}}}
			for _, probe := range []string{"run", "list", "search", "nonsense", "count", "completeness", "enumeration"} {
				ch := plan.Check{ID: probe, Mode: mode, Subject: sub, Preimage: plan.Object{"family": "sync", "probe": probe, "parameters": params, "expected": nil, "earlier": plan.Array{}}}
				if probe == "run" {
					ch.Keys = []plan.Object{plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)}
				}
				if probe == "list" || probe == "completeness" {
					ch.Keys = []plan.Object{plan.ProbeKey("sync", "list", plan.Array{"list", "--store"}, 1)}
				}
				if probe == "count" {
					ch.Keys = []plan.Object{plan.ProbeKey("sync", "count", plan.Array{"count"}, 1)}
				}
				checks = append(checks, ch)
			}
			source := &liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
				if k["kind"] == "enumeration" {
					body := `{"items":[{"id":1}],"next":"?page=2"}`
					if k["page"] == strictjson.Number("2") {
						body = `{"items":[{"id":2},{"id":3}]}`
					}
					r.Live.Exchanges = []observe.Exchange{{Position: 1, Class: "answered", Status: 200, Path: "items", ResponseBody: []byte(body)}}
					return r
				}

				switch k["probe"] {
				case "run":
					r.Live.Exchanges = []observe.Exchange{{Position: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":1,"name":"--supplied"},{"id":2,"name":"second"},{"id":3,"name":"third"}]}`)}}
				case "list", "search":
					r.Stdout = []byte(`[1,2,3]`)
				case "nonsense":
					r.Stdout = []byte(`[]`)
				case "count":
					r.Stdout = []byte(`3`)
				}
				r.StdoutSeen = int64(len(r.Stdout))
				return r
			}}
			got, err := CollectLive(plan.Plan{Checks: checks}, source, Options{RunDirectory: t.TempDir()})
			if err != nil {
				t.Fatal(err)
			}
			if len(got) != 8 {
				t.Fatalf("checks %d", len(got))
			}
			for _, ch := range got[1:] {
				if ch.Result.Outcome != "held" {
					t.Fatalf("%s %+v", ch.Plan.ID, ch.Result)
				}
			}
			var probes []any
			for _, k := range source.keys[1:] {
				if k["kind"] == "enumeration" {
					probes = append(probes, homeText(k["when"])+"_page")
				} else {
					probes = append(probes, k["probe"])
				}
			}
			want := []any{"before_page", "before_page", "run", "after_page", "after_page", "list", "search", "search", "search", "nonsense", "count"}
			if !reflect.DeepEqual(probes, want) {
				t.Fatalf("runs %v", probes)
			}
			for _, k := range source.keys {
				if k["probe"] == "search" {
					w := discoveryArray(k["words"])
					if len(w) != 3 || w[1] != "--store" || !strings.HasPrefix(homeText(w[2]), "--query=") {
						t.Fatalf("search words %v", w)
					}
				}
			}
		})
	}
}
