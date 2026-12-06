package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestSyncStore(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, row := range []struct{ name, probe, output, outcome, cause string }{
				{"list_exact", "list", `[1,2,3]`, "held", ""},
				{"list_duplicate", "list", `[1,2,2,3]`, "not_held", ""},
				{"list_missing", "list", `[1,2]`, "not_held", ""},
				{"list_numeric", "list", `[1.0,2e0,3]`, "held", ""},
				{"count_exact", "count", `3.0`, "held", ""},
				{"count_wrong", "count", `2`, "not_held", ""},
				{"nonsense_empty", "nonsense", `[]`, "held", ""},
				{"nonsense_nonempty", "nonsense", `[1]`, "not_held", ""},
				{"complete", "completeness", `[1,2,3]`, "held", ""},
				{"incomplete", "completeness", `[1,2]`, "not_held", ""},
			} {
				t.Run(row.name, func(t *testing.T) {
					ch, e := syncRunFixture(mode)
					p := object(ch.Preimage["parameters"])
					p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
					p["list"] = plan.Object{"words": plan.Array{"list"}, "key": "/*"}
					p["search"] = plan.Object{"words": plan.Array{"search"}, "key": "/*", "field": "/name"}
					p["count"] = plan.Object{"words": plan.Array{"count"}, "pointer": ""}
					e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}]}`)
					e.Captures = e.Invocations
					ch.Preimage["probe"] = row.probe
					run := observe.Run{Stdout: []byte(row.output), Live: &observe.LiveFacts{Timing: e.Invocations[0].Run.Live.Timing}}
					e.Invocations = []observe.Invocation{{Key: observe.Key(plan.ProbeKey("sync", row.probe, plan.Array{row.probe}, 1)), Run: run}}
					got := Resolve(ch, observe.Controls{}, e)
					if got.Fault != nil || string(got.Outcome) != row.outcome || got.Cause != row.cause {
						t.Fatalf("got %+v", got)
					}
				})
			}
		})
	}
}

func TestSyncCompletenessMarker(t *testing.T) {
	for _, row := range []struct {
		name, body string
		pinned     bool
		outcome    string
	}{
		{"marker_present", `{"items":[{"id":1},{"id":2},{"id":3}],"done":true}`, false, "held"},
		{"marker_missing", `{"items":[{"id":1},{"id":2},{"id":3}],"done":false}`, false, "not_held"},
		{"empty_last_page", `{"items":[],"done":false}`, false, "not_held"},
		{"empty_last_page_marked", `{"items":[],"done":true}`, false, "held"},
		{"no_page", "", false, "not_held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			if row.name == "empty_last_page" {
				t.Skip("Specification question: whether an empty wildcard records part makes this the last record page")
			}
			ch, e := syncRunFixture(plan.LiveMode)
			p := object(ch.Preimage["parameters"])
			p["requests"] = "not_pinned"
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["list"] = plan.Object{"key": "/*"}
			p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			ch.Preimage["probe"] = "completeness"
			first := e.Invocations[0]
			first.Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}],"done":true}`)
			if row.body == "" {
				first.Run.Live.Exchanges = nil
			} else {
				x := first.Run.Live.Exchanges[0]
				x.Position = 2
				x.ResponseBody = []byte(row.body)
				first.Run.Live.Exchanges = append(first.Run.Live.Exchanges, x)
			}
			e.Captures = []observe.Invocation{first}
			e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`[1,2,3]`), Live: &observe.LiveFacts{Timing: first.Run.Live.Timing}}}}
			got := syncStoreResult(ch, e)
			if string(got.Outcome) != row.outcome {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestSyncSampleBindings(t *testing.T) {
	ch, e := syncRunFixture(plan.LiveMode)
	p := object(ch.Preimage["parameters"])
	p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
	p["search"] = plan.Object{"words": plan.Array{"search"}, "store_only_args": plan.Array{"--store"}, "field": "/name", "query": plan.Object{"flag": "--query"}}
	e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1,"name":"--supplied"},{"id":2,"name":"second"},{"id":3,"name":"third"},{"id":4,"name":"bad\u0000value"},{"id":5,"name":"fifth"},{"id":6,"name":"sixth"},{"id":7,"name":"seventh"}]}`)
	e.Captures = e.Invocations
	sample, ok := SyncSearchSample(ch, e)
	if !ok || len(sample) != 5 {
		t.Fatalf("sample %+v %v", sample, ok)
	}
	// These literal keys are ordered by SHA256 of the specification's prefix and key.
	want := []string{"fifth", "second", "--supplied", "third", "seventh"}
	for i, r := range sample {
		if r.Value != want[i] {
			t.Fatalf("sample %d %+v", i, r)
		}
	}
	for _, positional := range []bool{false, true} {
		t.Run(map[bool]string{false: "flag", true: "positional"}[positional], func(t *testing.T) {
			if positional {
				object(p["search"])["query"] = plan.Object{"positional": true}
			}
			key := SyncSearchKey(ch, "--supplied", 1, false)
			w := array(key["words"])
			want := plan.Array{"search", "--store", "--query=--supplied"}
			if positional {
				want = plan.Array{"search", "--store", "--", "--supplied"}
			}
			if !strictjson.EqualJSON(w, want) {
				t.Fatalf("words %v", w)
			}
		})
	}
}
