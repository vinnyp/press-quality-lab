package collect

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

type syncSeedStub struct {
	liveStub
	failed bool
}

func (s *syncSeedStub) Invoke(k observe.Key, spec observe.Spec, in observe.LiveInput) (observe.Run, error) {
	if k["computation"] == nil {
		return s.liveStub.Invoke(k, spec, in)
	}
	s.keys = append(s.keys, k)
	if spec.HomeKind != "scratch" || in.Credentials != "none" {
		s.t.Fatal("seed context", spec, in)
	}
	code := 0
	if s.failed {
		code = 1
	}
	value, ok := strictjson.Read([]byte(`[{"key":1,"field":"first"},{"key":2,"field":"second"},{"key":3,"field":"third"}]`), strictjson.Bounds{Bytes: 1024, Depth: 10, NumberChars: 32, ExponentDigits: 4}, nil)
	if !ok {
		s.t.Fatal("fixture")
	}
	return observe.Run{End: observe.End{Code: code}, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: value}}, Live: &observe.LiveFacts{}}, nil
}
func TestSyncSeedSequence(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, state := range []string{"success", "failure", "placeholder"} {
				failed := state == "failure"
				blocked := state == "placeholder"
				name := state
				if failed {
					name = "failure"
				}
				t.Run(name, func(t *testing.T) {
					params := plan.Object{"command": plan.Array{"sync"}, "requests": "not_pinned", "seed_records": plan.Object{"argv": plan.Array{"compute"}, "budget_seconds": strictjson.Number("1")}, "records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"list"}, "key": "/*"}, "search": plan.Object{"words": plan.Array{"search"}, "field": "/name", "key": "/*", "query": plan.Object{"flag": "--query"}}, "count": plan.Object{"words": plan.Array{"count"}, "pointer": ""}}
					commands, live := plan.Array{}, plan.Array{}
					for _, w := range []string{"sync", "list", "search", "count"} {
						commands = append(commands, plan.Object{"words": plan.Array{w}, "class": "safe", "writes": false})
						live = append(live, plan.Object{"words": plan.Array{w}, "remote_effect": "none"})
					}
					sub := plan.Object{"commands": commands, "runbooks": plan.Array{}, "live": plan.Object{"commands": live, "sync": params}}
					checks := []plan.Check{{ID: "discovery", Mode: mode, Subject: sub, Preimage: plan.Object{"family": "discovery", "expected": nil, "earlier": plan.Array{}}}}
					for _, probe := range []string{"run", "list", "search", "nonsense", "count", "completeness"} {
						ch := plan.Check{ID: probe, Mode: mode, Subject: sub, Preimage: plan.Object{"family": "sync", "probe": probe, "parameters": params, "expected": nil, "earlier": plan.Array{}}}
						words := plan.Array{probe}
						if probe == "run" {
							words = plan.Array{"sync"}
						}
						if probe == "completeness" {
							words = plan.Array{"list"}
						}
						if probe != "search" && probe != "nonsense" {
							ch.Keys = []plan.Object{plan.ProbeKey("sync", probe, words, 1)}
						}
						checks = append(checks, ch)
					}
					if blocked {
						objectForSeed(sub)["base_url"] = plan.Object{"placeholder": "base"}
					}
					source := &syncSeedStub{failed: failed, liveStub: liveStub{t: t, change: func(k observe.Key, r observe.Run) observe.Run {
						switch k["probe"] {
						case "run":
							r.Live.Exchanges = []observe.Exchange{{Position: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[]}`)}}
						case "list", "search":
							r.Stdout = []byte(`[1,2,3]`)
						case "nonsense":
							r.Stdout = []byte(`[]`)
						case "count":
							r.Stdout = []byte(`3`)
						}
						r.StdoutSeen = int64(len(r.Stdout))
						return r
					}}}
					got, err := CollectLive(plan.Plan{Checks: checks}, source, Options{RunDirectory: t.TempDir()})
					if err != nil {
						t.Fatal(err)
					}
					if blocked {
						for _, k := range source.keys {
							if k["computation"] != nil {
								t.Fatal("placeholder ran seed")
							}
						}
						for _, ch := range got {
							if ch.Result.Reason != "placeholder_unfilled" {
								t.Fatal(ch.Plan.ID, ch.Result)
							}
						}
						return
					}
					if source.keys[0]["computation"] == nil {
						t.Fatal("seed did not precede first subject process", source.keys)
					}
					computations := 0
					searches := 0
					for _, k := range source.keys {
						if k["computation"] != nil {
							computations++
						}
						if k["probe"] == "search" {
							searches++
						}
					}
					if computations != 1 || failed && searches != 0 || !failed && searches != 3 {
						t.Fatal("runs", computations, searches)
					}
					for _, ch := range got[1:] {
						want := "held"
						if failed && ch.Plan.ID != "run" {
							want = "not_observed"
							if ch.Result.Reason != "computation_failed" {
								t.Fatal(ch.Plan.ID, ch.Result)
							}
						}
						if string(ch.Result.Outcome) != want {
							t.Fatal(ch.Plan.ID, ch.Result)
						}
					}
					if !failed && len(got[3].Plan.Keys) != 3 {
						t.Fatal("sample target count", got[3].Plan.Keys)
					}
				})
			}
		})
	}
}

func objectForSeed(sub plan.Object) plan.Object {
	if live, ok := sub["live"].(plan.Object); ok {
		return live
	}
	return nil
}
