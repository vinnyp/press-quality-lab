package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16RecordRunGate(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, probe := range []string{"list", "search", "nonsense", "count", "completeness", "enumeration"} {
			for _, row := range []struct {
				name, cause string
				change      func(*plan.Check, *Evidence)
			}{
				{"success", "", func(*plan.Check, *Evidence) {}},
				{"missing", "sync_ended", func(_ *plan.Check, e *Evidence) { e.Captures = nil }},
				{"over_budget", "sync_ended", func(_ *plan.Check, e *Evidence) { e.Captures[0].Run.Live.Timing.OverBudget = true }},
				{"at_ceiling", "sync_ended", func(_ *plan.Check, e *Evidence) { e.Captures[0].Run.Live.Timing.AtCeiling = true }},
				{"unpinned_failure", "remote_failed", func(c *plan.Check, e *Evidence) {
					object(c.Preimage["parameters"])["requests"] = "not_pinned"
					e.Captures[0].Run.Live.Exchanges[0].Class = "remote-failed"
				}},
				{"unpinned_other_position", "remote_failed", func(c *plan.Check, e *Evidence) {
					object(c.Preimage["parameters"])["requests"] = "not_pinned"
					x := e.Captures[0].Run.Live.Exchanges[0]
					y := x
					x.Class = "remote-failed"
					x.Status = 0
					x.ResponseBody = nil
					y.Position = 2
					e.Captures[0].Run.Live.Exchanges = []observe.Exchange{x, y}
				}},
				{"unpinned_refusal", "remote_refused", func(c *plan.Check, e *Evidence) {
					object(c.Preimage["parameters"])["requests"] = "not_pinned"
					e.Captures[0].Run.Live.Exchanges[0].Class = "remote-refused"
				}},
				{"mismatch_then_failure", "remote_failed", func(_ *plan.Check, e *Evidence) {
					x := &e.Captures[0].Run.Live.Exchanges[0]
					x.Path = "wrong"
					x.Class = "remote-failed"
				}},
				{"mismatch_then_refusal", "remote_refused", func(_ *plan.Check, e *Evidence) {
					x := &e.Captures[0].Run.Live.Exchanges[0]
					x.Path = "wrong"
					x.Class = "remote-refused"
				}},
				{"paged_state", "remote_state_differs", func(c *plan.Check, e *Evidence) {
					object(object(c.Preimage["parameters"])["requests"])["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
					e.Captures[0].Run.Live.Exchanges[0].Status = 404
				}},
				{"paged_bypass", "bypass", func(c *plan.Check, e *Evidence) {
					object(object(c.Preimage["parameters"])["requests"])["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
					x := &e.Captures[0].Run.Live.Exchanges[0]
					x.Status = 302
					x.OriginalLocation = "https://elsewhere.invalid/items"
				}},
				{"mismatch_then_state", "", func(_ *plan.Check, e *Evidence) {
					x := &e.Captures[0].Run.Live.Exchanges[0]
					x.Path = "wrong"
					x.Status = 404
				}},
				{"mismatch_then_bypass", "bypass", func(c *plan.Check, e *Evidence) {
					object(object(c.Preimage["parameters"])["requests"])["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
					x := &e.Captures[0].Run.Live.Exchanges[0]
					x.Path = "wrong"
					x.Status = 302
					x.OriginalLocation = "https://elsewhere.invalid/items"
				}},
			} {
				t.Run(string(mode)+"_"+probe+"_"+row.name, func(t *testing.T) {
					c, e := syncRunFixture(mode)
					e.Captures = e.Invocations
					e.Invocations = nil
					c.Preimage["probe"] = probe
					row.change(&c, &e)
					got := liveLevel7(c, observe.Controls{}, e)
					reason := Reason("precondition_unmet")
					if row.cause == "bypass" {
						reason = "network_unverifiable"
					}
					if row.cause == "" {
						if got.Level != 0 {
							t.Fatal(got)
						}
					} else if got.Outcome != NotObserved || got.Reason != reason || got.Cause != row.cause {
						t.Fatalf("got %+v want %s", got, row.cause)
					}
				})
			}
		}
	}

}

func TestU16StoreSourceBudget(t *testing.T) {
	for _, row := range []string{"success", "over_budget", "at_ceiling"} {
		t.Run(row, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			object(c.Subject["live"])["sync"] = c.Preimage["parameters"]
			e.Captures = e.Invocations
			e.Captures[0].Run.Live.Timing.OverBudget = row == "over_budget"
			e.Captures[0].Run.Live.Timing.AtCeiling = row == "at_ceiling"
			got := sourceLabelSyncCondition(c, e)
			if row == "success" {
				if got.Level != 0 {
					t.Fatal(got)
				}
			} else if got.Cause != "sync_ended" {
				t.Fatal(got)
			}
		})
	}
}

func TestU16NoSuccessor(t *testing.T) {
	for _, status := range []struct {
		name string
		code int
	}{{"success", 200}, {"server_error", 500}, {"own_refusal", 401}, {"redirect", 302}} {
		t.Run(status.name, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			p := object(c.Preimage["parameters"])
			seq := object(p["requests"])
			r := object(array(seq["requests"])[0])
			r["query"] = plan.Array{plan.Array{"page", "1"}}
			seq["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1"), "limit": strictjson.Number("2")}
			xs := e.Invocations[0].Run.Live.Exchanges
			x := xs[0]
			x.Query = [][2]string{{"page", "1"}}
			x.Status = status.code
			y := xs[0]
			y.Position = 2
			y.Query = [][2]string{{"page", "2"}}
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{x, y}
			got := syncRunSequence(c, e.Invocations[0].Run, e)
			if status.code == 200 {
				if got.Level != 0 {
					t.Fatal(got)
				}
			} else if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		})
	}
}

func TestU16CommandMarkerConsumers(t *testing.T) {
	for _, row := range []string{"expected_keys", "expected_exchanges", "completeness"} {
		t.Run(row, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			p := object(c.Preimage["parameters"])
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["list"] = plan.Object{"key": "/*"}
			object(array(object(c.Subject["live"])["commands"])[0])["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}],"done":true}`)
			y := x
			y.Position = 2
			y.ResponseBody = []byte(`{"items":[{"id":4}]}`)
			xs := []observe.Exchange{x, y}
			switch row {
			case "expected_keys":
				if got := syncExpectedKeys(c, []byte(`[]`), xs); len(got) != 3 {
					t.Fatal(got)
				}
			case "expected_exchanges":
				if got := syncExpectedExchanges(c, xs); len(got) != 1 {
					t.Fatal(got)
				}
			case "completeness":
				p["requests"] = "not_pinned"
				x.ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}]}`)
				e.Captures = e.Invocations
				e.Captures[0].Run.Live.Exchanges = []observe.Exchange{x}
				c.Preimage["probe"] = "completeness"
				e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`[1,2,3]`)}}}
				got := syncStoreResult(c, e)
				if got.Outcome != "not_held" || got.FailureKind != "predicate" {
					t.Fatal(got)
				}
			}
		})
	}
}

func TestU16SearchTruncationScope(t *testing.T) {
	for _, row := range []struct {
		name             string
		missingTruncated bool
		outcome          Outcome
	}{{"found_truncated", false, "not_held"}, {"missing_truncated", true, NotObserved}} {
		t.Run(row.name, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			p := object(c.Preimage["parameters"])
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["search"] = plan.Object{"field": "/name", "key": "/keys/*", "truncation": plan.Object{"pointer": "/cut", "value": true}}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1,"name":"a"},{"id":2,"name":"b"},{"id":3,"name":"c"}]}`)
			e.Captures = e.Invocations
			c.Preimage["probe"] = "search"
			e.Invocations = []observe.Invocation{{Run: observe.Run{Stdout: []byte(`{"keys":[],"cut":false}`)}}, {Run: observe.Run{Stdout: []byte(`{"keys":[1,2,3],"cut":true}`)}}, {Run: observe.Run{Stdout: []byte(`{"keys":[1,2,3],"cut":false}`)}}}
			if row.missingTruncated {
				e.Invocations[0].Run.Stdout = []byte(`{"keys":[],"cut":true}`)
			}
			got := syncStoreResult(c, e)
			if got.Outcome != row.outcome {
				t.Fatal(got)
			}
			if row.missingTruncated {
				if got.Reason != "precondition_unmet" || got.Cause != "listing_truncated" {
					t.Fatal(got)
				}
			} else if got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		})
	}
}

func TestU16MarkerBeforeListFailures(t *testing.T) {
	for _, row := range []string{"clean", "cut", "wrong_exit"} {
		t.Run(row, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			c.Preimage["probe"] = "completeness"
			p := object(c.Preimage["parameters"])
			p["requests"] = "not_pinned"
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["list"] = plan.Object{"key": "/*"}
			p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}]}`)
			e.Captures = e.Invocations
			run := observe.Run{Stdout: []byte(`[1,2,3]`), Live: &observe.LiveFacts{Timing: e.Captures[0].Run.Live.Timing}, StdoutCut: row == "cut"}
			if row == "wrong_exit" {
				run.End.Code = 1
			}
			e.Invocations = []observe.Invocation{{Run: run}}
			got := Resolve(c, observe.Controls{}, e)
			if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
			e.Captures[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}],"done":true}`)
			twin := Resolve(c, observe.Controls{}, e)
			switch row {
			case "clean":
				if twin.Outcome != "held" {
					t.Fatal(twin)
				}
			case "cut":
				if twin.Outcome != NotObserved || twin.Reason != "harness_fault" {
					t.Fatal(twin)
				}
			case "wrong_exit":
				if twin.Outcome != "not_held" || twin.FailureKind != "wrong_exit" {
					t.Fatal(twin)
				}
			}
		})
	}
}

// QL46 and QL52: a noncovered non2xx position has no successor,
// even when another literal request remains in the listed prefix.
func TestU16ListedNoSuccessor(t *testing.T) {
	for _, row := range []struct {
		name   string
		status int
	}{
		{"success", 200}, {"server_error", 500}, {"redirect", 302},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			seq := object(object(c.Preimage["parameters"])["requests"])
			first := object(array(seq["requests"])[0])
			seq["requests"] = plan.Array{first, first}
			x := e.Invocations[0].Run.Live.Exchanges[0]
			y := x
			x.Status = row.status
			y.Position = 2
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{x, y}
			got := syncRunSequence(c, e.Invocations[0].Run, e)
			if row.status == 200 {
				if got.Level != 0 {
					t.Fatal(got)
				}
			} else if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatal(got)
			}
		})
	}
}
