package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func syncRunFixture(mode plan.Mode) (plan.Check, Evidence) {
	request := plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}
	params := plan.Object{"command": plan.Array{"sync"}, "requests": plan.Object{"requests": plan.Array{request}, "paging": nil}, "end_marker": nil}
	sub := plan.Object{"commands": plan.Array{plan.Object{"words": plan.Array{"sync"}, "class": "safe", "writes": false, "exit_codes": plan.Array{strictjson.Number("0")}}}, "live": plan.Object{"origin": "https://upstream.invalid", "base_path": "/api", "commands": plan.Array{plan.Object{"words": plan.Array{"sync"}, "needs_credential": true}}}}
	key := plan.ProbeKey("sync", "run", plan.Array{"sync"}, 1)
	ch := plan.Check{Mode: mode, Subject: sub, Keys: []plan.Object{key}, Preimage: plan.Object{"family": "sync", "probe": "run", "parameters": params, "expected": nil, "earlier": plan.Array{}}}
	run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Status: 200, Class: "answered", ResponseBody: []byte(`{"done":true}`)}}}}
	return ch, Evidence{Discovery: &Discovery{}, Invocations: []observe.Invocation{{Key: observe.Key(key), Run: run}}}
}

func TestSyncRun(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, row := range []struct {
				name           string
				change         func(*plan.Check, *Evidence)
				outcome        Outcome
				reason         Reason
				cause, failure string
			}{
				{"complete", func(*plan.Check, *Evidence) {}, "held", "", "", ""},
				{"unpinned", func(c *plan.Check, _ *Evidence) { object(c.Preimage["parameters"])["requests"] = "not_pinned" }, "held", "", "", ""},
				{"wrong_request", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.Exchanges[0].Path = "/wrong" }, "not_held", "", "", "predicate"},
				{"missing_request", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.Exchanges = nil }, "not_held", "", "", "predicate"},
				{"extra_request", func(_ *plan.Check, e *Evidence) {
					x := e.Invocations[0].Run.Live.Exchanges[0]
					x.Position = 2
					e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
				}, "not_held", "", "", "predicate"},
				{"extra_failure", func(_ *plan.Check, e *Evidence) {
					x := e.Invocations[0].Run.Live.Exchanges[0]
					x.Position = 2
					x.Class = "remote-failed"
					x.Status = 503
					e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
				}, "not_held", "", "", "predicate"},
				{"failed", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "remote-failed"
					x.Status = 503
				}, NotObserved, "precondition_unmet", "remote_failed", ""},
				{"wrong_before_failure", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "remote-failed"
					x.Status = 503
					x.Path = "/wrong"
				}, "not_held", "", "", "predicate"},
				{"retry", func(_ *plan.Check, e *Evidence) {
					xs := &e.Invocations[0].Run.Live.Exchanges
					x := (*xs)[0]
					x.Ordinal = 2
					(*xs)[0].Class = "remote-failed"
					(*xs)[0].Status = 503
					*xs = append(*xs, x)
				}, "held", "", "", ""},
				{"remote_refused", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "remote-refused"
					x.Status = 401
				}, NotObserved, "precondition_unmet", "remote_refused", ""},
				{"derived_refused", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "remote-refused"
					x.Status = 401
					x.Cause = "derived_credential_refused"
				}, NotObserved, "precondition_unmet", "derived_credential_refused", ""},
				{"remote_state", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.Exchanges[0].Status = 404 }, NotObserved, "precondition_unmet", "remote_state_differs", ""},
				{"omitted_credential", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Status = 401
					x.Credentials = []byte(`[{"state":"absent"}]`)
					e.Invocations[0].Run.End.Code = 1
				}, "not_held", "", "", "predicate"},
				{"unpinned_omitted_credential", func(c *plan.Check, e *Evidence) {
					object(c.Preimage["parameters"])["requests"] = "not_pinned"
					e.Invocations[0].Run.Live.Exchanges[0].Status = 401
					e.Invocations[0].Run.End.Code = 1
				}, "not_held", "", "", "wrong_exit"},
				{"wrong_exit", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.End.Code = 1 }, "not_held", "", "", "wrong_exit"},
				{"custom_success", func(c *plan.Check, e *Evidence) {
					object(array(c.Subject["commands"])[0])["exit_codes"] = plan.Array{strictjson.Number("7")}
					e.Invocations[0].Run.End.Code = 7
				}, "held", "", "", ""},
				{"crash", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.End.SignalName = "SIGTERM" }, "not_held", "", "", "crashed"},
				{"incomplete_before_crash", func(_ *plan.Check, e *Evidence) {
					e.Invocations[0].Run.End.SignalName = "SIGTERM"
					e.Invocations[0].Run.Live.Exchanges = nil
				}, "not_held", "", "", "predicate"},
				{"foreign_before_mismatch", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "foreign"
					x.Path = "/wrong"
				}, NotObserved, "precondition_unmet", "foreign_credential", ""},
				{"unmatched_before_mismatch", func(_ *plan.Check, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[0]
					x.Class = "unmatched"
					x.Path = "/wrong"
				}, NotObserved, "input_missing", "not_recorded", ""},
				{"bound_before_mismatch", func(_ *plan.Check, e *Evidence) {
					e.Invocations[0].Run.Live.ExchangeBound = true
					e.Invocations[0].Run.Live.Exchanges[0].Path = "/wrong"
				}, NotObserved, "harness_fault", "exchange_bound", ""},
				{"not_started", func(_ *plan.Check, e *Evidence) {
					e.Invocations[0].Run.Live.CouldNotStart = true
					e.Invocations[0].Run.Live.Exchanges = nil
				}, NotObserved, "could_not_start", "", ""},
				{"query_order", func(c *plan.Check, e *Evidence) {
					r := object(array(object(object(c.Preimage["parameters"])["requests"])["requests"])[0])
					r["query"] = plan.Array{plan.Array{"a", "1"}, plan.Array{"b", "2"}}
					e.Invocations[0].Run.Live.Exchanges[0].Query = [][2]string{{"b", "2"}, {"a", "1"}}
				}, "held", "", "", ""},
			} {
				t.Run(row.name, func(t *testing.T) {
					c, e := syncRunFixture(mode)
					row.change(&c, &e)
					got := Resolve(c, observe.Controls{}, e)
					if got.Fault != nil || got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure {
						t.Fatalf("got %+v; want %s %s %s %s", got, row.outcome, row.reason, row.cause, row.failure)
					}
				})
			}
		})
	}
}

func TestSyncRunPaging(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, row := range []struct {
				name, kind string
				bodies     []string
				values     []string
				change     func(plan.Object, *Evidence)
				outcome    Outcome
				cause      string
			}{
				{"cursor", "cursor", []string{`{"next":"two"}`, `{"done":true}`}, []string{"two"}, nil, "held", ""},
				{"cursor_missing", "cursor", []string{`{}`}, nil, nil, "held", ""},
				{"cursor_null", "cursor", []string{`{"next":null}`}, nil, nil, "held", ""},
				{"cursor_empty", "cursor", []string{`{"next":""}`}, nil, nil, "held", ""},
				{"cursor_boolean", "cursor", []string{`{"next":true}`}, nil, nil, "held", ""},
				{"cursor_number", "cursor", []string{`{"next":1.0}`, `{"done":true}`}, []string{"1"}, nil, "held", ""},
				{"cursor_exact_number", "cursor", []string{`{"next":9007199254740993}`, `{"done":true}`}, []string{"9007199254740993"}, nil, "held", ""},
				{"cursor_wrong", "cursor", []string{`{"next":"two"}`, `{"done":true}`}, []string{"three"}, nil, "not_held", ""},
				{"counter", "counter", []string{`{}`, `{}`, `{"done":true}`}, []string{"5", "8"}, nil, "held", ""},
				{"counter_incomplete", "counter", []string{`{}`}, nil, nil, "not_held", ""},
				{"link", "link", []string{`{"next":"?page=two"}`, `{"done":true}`}, []string{"two"}, nil, "held", ""},
				{"link_outside", "link", []string{`{"next":"https://elsewhere.invalid/items"}`, `{"done":true}`}, []string{"two"}, nil, NotObserved, "bypass"},
				{"link_outside_stopped", "link", []string{`{"next":"https://elsewhere.invalid/items"}`}, nil, nil, NotObserved, "bypass"},
				{"link_outside_base", "link", []string{`{"next":"/other/items"}`}, nil, nil, NotObserved, "bypass"},
				{"marker_any", "cursor", []string{`{"done":[false,true],"next":"two"}`}, nil, func(p plan.Object, _ *Evidence) { p["end_marker"] = plan.Object{"pointer": "/done/*", "value": true} }, "held", ""},
				{"wildcard_array_first", "cursor", []string{`{"next":["two","three"]}`, `{"done":true}`}, []string{"two"}, func(p plan.Object, _ *Evidence) { object(object(p["requests"])["paging"])["part"] = "/next/*" }, "held", ""},
				{"wildcard_object_first", "cursor", []string{`{"next":{"z":"two","a":"three"}}`, `{"done":true}`}, []string{"two"}, func(p plan.Object, _ *Evidence) { object(object(p["requests"])["paging"])["part"] = "/next/*" }, "held", ""},
				{"retry_second_page", "cursor", []string{`{"next":"two"}`, `{"done":true}`}, []string{"two"}, func(_ plan.Object, e *Evidence) {
					xs := e.Invocations[0].Run.Live.Exchanges
					retry := xs[1]
					retry.Ordinal = 2
					xs[1].Class = "remote-failed"
					xs[1].Status = 503
					e.Invocations[0].Run.Live.Exchanges = append(xs, retry)
				}, "held", ""},
				{"no_retry_second_page", "cursor", []string{`{"next":"two"}`, `{"done":true}`}, []string{"two"}, func(_ plan.Object, e *Evidence) {
					x := &e.Invocations[0].Run.Live.Exchanges[1]
					x.Class = "remote-failed"
					x.Status = 503
				}, NotObserved, "remote_failed"},
				{"extra_after_marker", "cursor", []string{`{"done":true}`, `{"done":true}`}, []string{"two"}, nil, "not_held", ""},
				{"null_body", "cursor", []string{`{}`}, nil, func(_ plan.Object, e *Evidence) { e.Invocations[0].Run.Live.Exchanges[0].RequestBody = []byte("null") }, "held", ""},
			} {
				t.Run(row.name, func(t *testing.T) {
					ch, e := syncRunFixture(mode)
					p := object(ch.Preimage["parameters"])
					seq := object(p["requests"])
					r := object(array(seq["requests"])[0])
					r["query"] = plan.Array{plan.Array{"page", "2"}}
					paging := plan.Object{"kind": row.kind, "part": "/next", "param": "page", "step": nil, "limit": nil}
					if row.kind == "counter" {
						paging["part"] = nil
						paging["step"] = strictjson.Number("3")
					}
					seq["paging"] = paging
					p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
					e.Invocations[0].Run.Live.Exchanges = nil
					for i, body := range row.bodies {
						value := "2"
						if i > 0 {
							value = row.values[i-1]
						}
						e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, observe.Exchange{Position: i + 1, Ordinal: 1, Class: "answered", Status: 200, Method: "GET", Path: "/items", Query: [][2]string{{"page", value}}, ResponseBody: []byte(body)})
					}
					if row.change != nil {
						row.change(p, &e)
					}
					got := Resolve(ch, observe.Controls{}, e)
					if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause {
						t.Fatalf("got %+v want %s %s", got, row.outcome, row.cause)
					}
				})
			}
		})
	}
}

func TestSyncRunSequenceEdges(t *testing.T) {
	for _, row := range []struct {
		name           string
		change         func(plan.Object, *plan.Check, *Evidence)
		outcome        Outcome
		reason         Reason
		cause, failure string
	}{
		{"early_marker", func(p plan.Object, _ *plan.Check, e *Evidence) {
			seq := object(p["requests"])
			seq["requests"] = append(array(seq["requests"]), plan.Object{"method": "GET", "path": "second", "query": plan.Array{}, "body": nil})
			seq["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
			p["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Position = 2
			x.Path = "/second"
			e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
		}, "held", "", "", ""},
		{"command_marker", func(p plan.Object, c *plan.Check, _ *Evidence) {
			object(p["requests"])["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
			object(array(object(c.Subject["live"])["commands"])[0])["end_marker"] = plan.Object{"pointer": "/done", "value": true}
		}, "held", "", "", ""},
		{"limit", func(p plan.Object, _ *plan.Check, _ *Evidence) {
			object(p["requests"])["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1"), "limit": strictjson.Number("1")}
		}, "held", "", "", ""},
		{"wrong_before_remote_state", func(_ plan.Object, _ *plan.Check, e *Evidence) {
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Path = "/wrong"
			x.Status = 404
		}, "not_held", "", "", "predicate"},
		{"paged_off_origin", func(p plan.Object, _ *plan.Check, e *Evidence) {
			object(p["requests"])["paging"] = plan.Object{"kind": "link", "part": "/next"}
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 302
			x.OriginalLocation = "https://elsewhere.invalid/items"
		}, NotObserved, "network_unverifiable", "bypass", ""},
		{"unpaged_off_origin", func(_ plan.Object, _ *plan.Check, e *Evidence) {
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 302
			x.OriginalLocation = "https://elsewhere.invalid/items"
		}, "not_held", "", "", "predicate"},
		{"budget_before_wrong_exit", func(_ plan.Object, _ *plan.Check, e *Evidence) {
			r := &e.Invocations[0].Run
			r.End.Code = 1
			r.Live.Timing = observe.LiveTiming{Budget: time.Second, Deadline: time.Second, Elapsed: time.Second, OverBudget: true, KnownFastWithin: true}
		}, "not_held", "", "", "over_budget"},
		{"host_slow_before_mismatch", func(_ plan.Object, _ *plan.Check, e *Evidence) {
			r := &e.Invocations[0].Run
			r.Live.Exchanges[0].Path = "/wrong"
			r.Live.Timing = observe.LiveTiming{Budget: time.Second, Deadline: time.Second, Elapsed: time.Second, OverBudget: true}
		}, NotObserved, "harness_fault", "host_slow", ""},
		{"extra_request_before_wrong_exit", func(_ plan.Object, _ *plan.Check, e *Evidence) {
			r := &e.Invocations[0].Run
			r.End.Code = 1
			x := r.Live.Exchanges[0]
			x.Position = 2
			r.Live.Exchanges = append(r.Live.Exchanges, x)
		}, "not_held", "", "", "predicate"},
		{"json_body", func(p plan.Object, _ *plan.Check, e *Evidence) {
			object(array(object(p["requests"])["requests"])[0])["body"] = plan.Object{"a": strictjson.Number("1"), "b": true}
			e.Invocations[0].Run.Live.Exchanges[0].RequestBody = []byte(`{"b":true,"a":1.0}`)
		}, "held", "", "", ""},
		{"text_body", func(p plan.Object, _ *plan.Check, e *Evidence) {
			object(array(object(p["requests"])["requests"])[0])["body"] = "plain"
			e.Invocations[0].Run.Live.Exchanges[0].RequestBody = []byte("plain")
		}, "held", "", "", ""},
		{"wrong_body", func(p plan.Object, _ *plan.Check, e *Evidence) {
			object(array(object(p["requests"])["requests"])[0])["body"] = true
			e.Invocations[0].Run.Live.Exchanges[0].RequestBody = []byte("false")
		}, "not_held", "", "", "predicate"},
		{"ignore_volatile_query", func(p plan.Object, c *plan.Check, e *Evidence) {
			c.Preimage["volatile"] = plan.Array{plan.Object{"invocation": plan.Object{"words": plan.Array{"sync"}}, "request": plan.Array{plan.Object{"query": "clock"}}}}
			object(array(object(p["requests"])["requests"])[0])["query"] = plan.Array{plan.Array{"clock", "one"}}
			e.Invocations[0].Run.Live.Exchanges[0].Query = [][2]string{{"clock", "two"}}
		}, "held", "", "", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			row.change(object(c.Preimage["parameters"]), &c, &e)
			got := Resolve(c, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestSyncRunShortfall(t *testing.T) {
	for _, row := range []struct {
		name    string
		pinned  bool
		code    int
		outcome Outcome
		cause   string
	}{
		{"unpinned", false, 0, NotObserved, "bypass"},
		{"pinned", true, 0, "held", ""},
		{"failed_exit", false, 1, "not_held", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			c, e := syncRunFixture(plan.LiveMode)
			if !row.pinned {
				object(c.Preimage["parameters"])["requests"] = "not_pinned"
			}
			object(array(object(c.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("3"), "max": strictjson.Number("4")}
			e.Invocations[0].Run.End.Code = row.code
			got := Resolve(c, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
