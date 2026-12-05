package decide

import (
	"reflect"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestLiveDeterminism(t *testing.T) {
	for _, row := range []struct {
		name    string
		change  func(*plan.Check, *Evidence)
		outcome Outcome
		reason  Reason
		cause   string
		size    int64
		failure string
	}{
		{"equal", func(*plan.Check, *Evidence) {}, "held", "", "", 7, ""},
		{"volatile response", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["volatile"] = plan.Array{plan.Object{"response": plan.Array{"/clock"}}}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"n":1,"clock":1}`)
			e.Invocations[1].Run.Live.Exchanges[0].ResponseBody = []byte(`{"n":1,"clock":9}`)
		}, "held", "", "", 7, ""},
		{"empty red", func(_ *plan.Check, e *Evidence) {
			e.Invocations[0].Run.Stdout = []byte("null")
			e.Invocations[1].Run.Stdout = []byte("[]")
		}, "not_held", "", "", 0, "predicate"},
		{"changed output", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Stdout = []byte(`{"n":2}`) }, "not_held", "", "", 7, "predicate"},
		{"failed run", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.End.Code = 1 }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"no answers", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.Exchanges = nil }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"empty answer", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.Exchanges[0].ResponseBody = []byte("null") }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"different requests", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.Exchanges[0].Path = "/other" }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"different responses", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.Exchanges[0].Status = 201 }, NotObserved, "precondition_unmet", "remote_data_changed", -1, ""},
		{"cut", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.StdoutCut = true }, NotObserved, "harness_fault", "", -1, ""},
		{"wholly volatile", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["volatile"] = plan.Array{plan.Object{"output": plan.Array{plan.Object{"pointer": "/n"}}}}
		}, NotObserved, "empty_target", "empty_comparison", 0, ""},
		{"base urls", func(_ *plan.Check, e *Evidence) {
			for i := range e.Invocations {
				e.Invocations[i].Run.Live.BaseURL = []string{"http://one/a", "http://two/b"}[i]
				e.Invocations[i].Run.Stdout = []byte(e.Invocations[i].Run.Live.BaseURL)
			}
		}, "held", "", "", 10, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "determinism", "probe": nil, "expected": nil, "earlier": plan.Array{}}}
			e := Evidence{Discovery: &Discovery{}}
			for range 2 {
				e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(`{"n":1}`), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[1]}`)}}}}})
			}
			row.change(&ch, &e)
			got := Resolve(ch, observe.Controls{}, e)
			size := int64(-1)
			if got.TargetSize != nil {
				size = *got.TargetSize
			}
			if got.Fault != nil || got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure || size != row.size {
				t.Fatalf("got %+v size=%d", got, size)
			}
		})
	}
}
func TestLiveDeterminismChainPairing(t *testing.T) {
	for _, row := range []struct {
		name    string
		change  func(*plan.Check, *Evidence)
		outcome Outcome
		reason  Reason
		cause   string
		size    int64
		failure string
	}{
		{"equal", func(*plan.Check, *Evidence) {}, "held", "", "", 7, ""},
		{"more chains in first", func(_ *plan.Check, e *Evidence) {
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Position = 2
			e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
		}, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"more chains in second", func(_ *plan.Check, e *Evidence) {
			x := e.Invocations[1].Run.Live.Exchanges[0]
			x.Position = 2
			e.Invocations[1].Run.Live.Exchanges = append(e.Invocations[1].Run.Live.Exchanges, x)
		}, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"last answered retry", func(_ *plan.Check, e *Evidence) {
			for i := range e.Invocations {
				x := e.Invocations[i].Run.Live.Exchanges[0]
				x.Ordinal = 2
				if i == 1 {
					x.ResponseBody = []byte(`{"items":[2]}`)
				}
				e.Invocations[i].Run.Live.Exchanges = append(e.Invocations[i].Run.Live.Exchanges, x)
			}
		}, NotObserved, "precondition_unmet", "remote_data_changed", -1, ""},
		{"first answered differs last equal", func(_ *plan.Check, e *Evidence) {
			for i := range e.Invocations {
				x := e.Invocations[i].Run.Live.Exchanges[0]
				x.Ordinal = 2
				e.Invocations[i].Run.Live.Exchanges = append(e.Invocations[i].Run.Live.Exchanges, x)
			}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[9]}`)
		}, "held", "", "", 7, ""},
		{"retry versus single answer", func(_ *plan.Check, e *Evidence) {
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Ordinal = 2
			e.Invocations[0].Run.Live.Exchanges[0].Class = "remote-failed"
			e.Invocations[0].Run.Live.Exchanges[0].Status = 503
			e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
		}, "held", "", "", 7, ""},
		{"unanswered chain", func(_ *plan.Check, e *Evidence) {
			for i := range e.Invocations {
				x := e.Invocations[i].Run.Live.Exchanges[0]
				x.Position, x.Class, x.ResponseBody = 2, "remote-failed", nil
				e.Invocations[i].Run.Live.Exchanges = append(e.Invocations[i].Run.Live.Exchanges, x)
			}
		}, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"ignore refusal", func(_ *plan.Check, e *Evidence) {
			e.Invocations[1].Run.Live.Exchanges = append(e.Invocations[1].Run.Live.Exchanges, observe.Exchange{Position: 2, Refusal: "QL44"})
		}, "held", "", "", 7, ""},
		{"signal", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.End.Signal = 9 }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"signal name", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.End.SignalName = "TERM" }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"engine killed", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.End.EngineKilled = true }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
		{"could not start", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.CouldNotStart = true }, NotObserved, "precondition_unmet", "runs_not_comparable", -1, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "determinism", "probe": nil, "expected": nil, "earlier": plan.Array{}}}
			e := Evidence{Discovery: &Discovery{}}
			for range 2 {
				e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(`{"n":1}`), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: []byte(`{"items":[1]}`)}}}}})
			}
			row.change(&ch, &e)
			got := liveDeterminism(ch, e)
			size := int64(-1)
			if got.TargetSize != nil {
				size = *got.TargetSize
			}
			if got.Fault != nil || got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != row.cause || got.FailureKind != row.failure || size != row.size {
				t.Fatalf("got %+v size=%d", got, size)
			}
		})
	}
}
func TestComparisonParts(t *testing.T) {
	parts := strictjson.Array{strictjson.Object{"pattern": "[0-9]{4}-[0-9]{2}"}, strictjson.Object{"pointer": "/rows/*/clock"}}
	a, n := comparisonBody([]byte(`{"rows":[{"clock":1,"value":2}],"at":"2026-12"}`), parts, true)
	b, m := comparisonBody([]byte(`{"rows":[{"clock":8,"value":2}],"at":"2025-11"}`), parts, true)
	if !reflect.DeepEqual(a, b) || n != m || n != 40 {
		t.Fatalf("%s %s sizes %d %d", a, b, n, m)
	}
}

func TestLiveRequestChains(t *testing.T) {
	ch := plan.Check{Preimage: plan.Object{}}
	request := observe.Exchange{Position: 1, Method: "GET", Path: "/items", Class: "remote-failed", EndKnown: true, Ended: 2 * time.Millisecond}
	for _, row := range []struct {
		name      string
		change    func([]observe.Exchange)
		positions []int
	}{
		{"retry", func([]observe.Exchange) {}, []int{1, 1}},
		{"same floored millisecond", func(xs []observe.Exchange) {
			xs[0].Ended = 2900 * time.Microsecond
			xs[1].Started = 2100 * time.Microsecond
		}, []int{1, 1}},
		{"hedge", func(xs []observe.Exchange) { xs[1].Started = time.Millisecond }, []int{1, 2}},
		{"repeat after answer", func(xs []observe.Exchange) { xs[0].Class = "answered"; xs[0].Status = 200 }, []int{1, 2}},
		{"different request", func(xs []observe.Exchange) { xs[1].Path = "/other" }, []int{1, 2}},
		{"redirect", func(xs []observe.Exchange) {
			xs[0].Class = "answered"
			xs[0].Status = 302
			xs[0].Location = "/next?q=1"
			xs[1].Path = "/next"
			xs[1].Query = [][2]string{{"q", "1"}}
		}, []int{1, 1}},
	} {
		t.Run(row.name, func(t *testing.T) {
			xs := []observe.Exchange{request, request}
			xs[1].Position = 2
			xs[1].Started = 3 * time.Millisecond
			xs[1].Ended = 4 * time.Millisecond
			xs[1].Class = "answered"
			xs[1].Status = 200
			row.change(xs)
			PositionLiveExchanges(ch, xs)
			for i, x := range xs {
				ordinal := 1
				if i == 1 && row.positions[0] == row.positions[1] {
					ordinal = 2
				}
				if x.Position != row.positions[i] || x.Ordinal != ordinal {
					t.Fatalf("%+v", xs)
				}
			}
		})
	}
}
func TestComparisonSizeAndExactness(t *testing.T) {
	for _, row := range []struct {
		raw  string
		size int64
	}{
		{"null", 0}, {"{VOLATILE}", 10}, {`{"empty":[null,"",{}]}`, 0}, {`{"n":0}`, 7},
		{" \t\r\n\f\v ", 0}, {"\u00a0", 2}, {`"{VOLATILE}"`, 0}, {`"a{VOLATILE}"`, 13},
	} {
		_, n := comparisonBody([]byte(row.raw), nil, true)
		if n != row.size {
			t.Fatalf("%q size %d want %d", row.raw, n, row.size)
		}
	}
	a, _ := comparisonBody([]byte(`{"n":9007199254740992}`), nil, false)
	b, _ := comparisonBody([]byte(`{"n":9007199254740993}`), nil, false)
	if reflect.DeepEqual(a, b) {
		t.Fatal("rounded distinct JSON numbers")
	}
}

func TestLiveVolatileSelector(t *testing.T) {
	for _, selector := range []plan.Object{{"words": plan.Array{"list"}}, {"tool": "list"}} {
		ch := plan.Check{Preimage: plan.Object{"invocation": selector, "volatile": plan.Array{
			plan.Object{"invocation": plan.Object{"words": plan.Array{"other"}}, "output": plan.Array{plan.Object{"pointer": "/n"}}},
			plan.Object{"invocation": selector, "response": plan.Array{"/clock"}, "request": plan.Array{plan.Object{"query": "clock"}}},
		}}}
		e := Evidence{}
		for _, body := range []string{`{"n":1,"clock":1}`, `{"n":1,"clock":9}`} {
			e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Stdout: []byte(`{"n":1}`), Live: &observe.LiveFacts{Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Class: "answered", Status: 200, ResponseBody: []byte(body)}}}}})
		}
		got := liveDeterminism(ch, e)
		if got.Outcome != "held" || got.TargetSize == nil || *got.TargetSize != 7 {
			t.Fatalf("selector %v result %+v", selector, got)
		}
		xs := []observe.Exchange{{Position: 1, Method: "GET", Path: "/items", Class: "remote-failed", EndKnown: true, Ended: time.Millisecond, Query: [][2]string{{"clock", "1"}}}, {Position: 2, Method: "GET", Path: "/items", Class: "answered", Started: 2 * time.Millisecond, Query: [][2]string{{"clock", "2"}}}}
		PositionLiveExchanges(ch, xs)
		if xs[1].Position != 1 || xs[1].Ordinal != 2 {
			t.Fatalf("selector %v chain %+v", selector, xs)
		}
	}
}
