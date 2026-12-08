package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func syncReviewFixture(probe string, two bool) (plan.Check, Evidence) {
	ch, e := syncRunFixture(plan.LiveMode)
	p := object(ch.Preimage["parameters"])
	p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
	p["list"] = plan.Object{"words": plan.Array{"list"}, "key": "/keys/*"}
	p["search"] = plan.Object{"words": plan.Array{"search"}, "key": "/keys/*", "field": "/name"}
	p["count"] = plan.Object{"words": plan.Array{"count"}, "pointer": ""}
	body := `{"items":[{"id":1,"name":"first"},{"id":2,"name":"second"},{"id":3,"name":"third"}]}`
	if two {
		body = `{"items":[{"id":1,"name":"first"},{"id":2,"name":"second"}]}`
	}
	e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(body)
	e.Captures = e.Invocations
	ch.Preimage["probe"] = probe
	e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`{"keys":[1,2,3]}`), Live: &observe.LiveFacts{Timing: e.Captures[0].Run.Live.Timing}}}}
	return ch, e
}

func TestSyncStoreTruncation(t *testing.T) {
	for _, probe := range []string{"list", "completeness"} {
		for _, form := range []string{"pointer", "stderr"} {
			for _, whole := range []bool{true, false} {
				name := probe + "_" + form + "_missing"
				if whole {
					name = probe + "_" + form + "_whole"
				}
				t.Run(name, func(t *testing.T) {
					ch, e := syncReviewFixture(probe, false)
					d := object(object(ch.Preimage["parameters"])["list"])
					d["truncation"] = plan.Object{"pointer": "/cut", "value": true}
					if form == "stderr" {
						d["truncation"] = plan.Object{"stream": "stderr", "contains": "capped"}
					}
					output := `{"keys":[1,2,3],"cut":true}`
					if !whole {
						output = `{"keys":[1,2],"cut":true}`
					}
					e.Invocations[0].Run.Stdout = []byte(output)
					e.Invocations[0].Run.Stderr = []byte("capped")
					got := Resolve(ch, observe.Controls{}, e)
					if probe == "completeness" && whole {
						if got.Outcome != "not_held" || got.FailureKind != "predicate" {
							t.Fatal(got)
						}
					} else if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "listing_truncated" {
						t.Fatal(got)
					}
				})
			}
		}
	}
}

func TestSyncStoreRecordFloor(t *testing.T) {
	for _, probe := range []string{"list", "search", "nonsense", "count", "completeness"} {
		for _, correct := range []bool{true, false} {
			name := probe + "_wrong"
			if correct {
				name = probe + "_correct"
			}
			t.Run(name, func(t *testing.T) {
				ch, e := syncReviewFixture(probe, true)
				output := `{"keys":[1,2]}`
				if !correct {
					output = `{"keys":[1]}`
				}
				if probe == "count" {
					output = `2`
					if !correct {
						output = `1`
					}
				}
				if probe == "nonsense" {
					output = `{"keys":[]}`
					if !correct {
						output = `{"keys":[1]}`
					}
				}
				e.Invocations[0].Run.Stdout = []byte(output)
				if probe == "search" {
					// Both runs return both keys; no production sampling oracle is needed.
					if !correct {
						e.Invocations[0].Run.Stdout = []byte(`{"keys":[]}`)
					}
					e.Invocations = append(e.Invocations, e.Invocations[0])
				}
				got := Resolve(ch, observe.Controls{}, e)
				if correct {
					if got.Outcome != NotObserved || got.Reason != "empty_target" || got.Cause != "record_floor" {
						t.Fatal(got)
					}
				} else if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatal(got)
				}
			})
		}
	}
}

func TestSyncEarlyMarkerExpected(t *testing.T) {
	for _, pinned := range []bool{true, false} {
		name := "unpinned"
		if pinned {
			name = "two_listed"
		}
		t.Run(name, func(t *testing.T) {
			ch, _ := syncReviewFixture("list", false)
			p := object(ch.Preimage["parameters"])
			p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			if pinned {
				seq := object(p["requests"])
				seq["requests"] = append(array(seq["requests"]), plan.Object{"method": "GET", "path": "second", "query": plan.Array{}, "body": nil})
			} else {
				p["requests"] = "not_pinned"
			}
			xs := []observe.Exchange{{Position: 1, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":1}],"done":true}`)}, {Position: 2, Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[{"id":2}]}`)}}
			got := syncExpectedKeys(ch, []byte(`[]`), xs)
			if len(got) != 2 || !got["1"] || !got["2"] {
				t.Fatal(got)
			}
			exchanges := syncExpectedExchanges(ch, xs)
			if len(exchanges) != 2 || exchanges[1].Position != 2 {
				t.Fatal(exchanges)
			}
		})
	}
}

func TestSyncSeedShape(t *testing.T) {
	for _, row := range []struct {
		name, raw string
		valid     bool
	}{
		{"valid", `[{"key":1,"field":"first"},{"key":2,"field":"second"},{"key":3,"field":"third"}]`, true},
		{"missing_field", `[{"key":1}]`, false}, {"missing_key", `[{"field":"first"}]`, false}, {"non_object", `[1]`, false}, {"non_array", `{"key":1,"field":"first"}`, false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := syncReviewFixture("list", false)
			object(ch.Preimage["parameters"])["seed_records"] = plan.Object{"argv": plan.Array{"compute"}}
			value, ok := strictjson.Read([]byte(row.raw), strictjson.Bounds{Bytes: 1024, Depth: 10, NumberChars: 32, ExponentDigits: 4}, nil)
			if !ok {
				t.Fatal("fixture")
			}
			e.Captures = append(e.Captures, observe.Invocation{Key: observe.Key{"computation": plan.Array{"compute"}}, Run: observe.Run{Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: value}}}})
			got := Resolve(ch, observe.Controls{}, e)
			if row.valid {
				if got.Outcome != "held" {
					t.Fatal(got)
				}
			} else if got.Outcome != NotObserved || got.Reason != "computation_failed" {
				t.Fatal(got)
			}
		})
	}
}
