package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestM2CallsExceededPositionOrder(t *testing.T) {
	ch, e := u17BFixture()
	e.Invocations[0].Key["kind"] = "step"
	object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": nil, "max": strictjson.Number("2")}
	f := e.Invocations[0].Run.Live
	f.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true}
	// The retry arrives after position two, but counts before it (QL40's
	// "Which call calls_exceeded names" reading of 2026-12-06).
	f.Exchanges = []observe.Exchange{
		{Class: "remote-failed", Method: "GET", Position: 1, Ordinal: 1},
		{Class: "answered", Method: "POST", Position: 2, Ordinal: 1, Status: 200},
		{Class: "answered", Method: "GET", Position: 1, Ordinal: 2, Status: 200},
	}
	got := Resolve(ch, observe.Controls{}, e)
	want := `{"key":{"kind":"step","runbook":"book","step":"own"},"method":"POST","ordinal":1,"position":2}`
	if got.Fault != nil || got.Outcome != NotObserved || got.Cause != "calls_exceeded" || got.CauseExchange != want {
		t.Fatalf("got %+v want exchange %s", got, want)
	}
}

func TestM2TruncationBeforeToolCondition(t *testing.T) {
	ch, e := u17BFixture()
	ch.Preimage["invocation"] = plan.Object{"tool": "read"}
	ch.Preimage["dimension"] = "completeness-signaling"
	ch.Preimage["parameters"] = plan.Object{"expects_truncation": true}
	ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"own"}}
	object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read", "end_marker": plan.Object{"pointer": "/done", "value": true}}}}
	e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"done":true}`)
	e.Invocations[0].Run.Live.MCP = &observe.MCPFacts{Kind: "result", Cut: true}
	got, step := liveInvocationDecision(ch, e.Invocations[0].Run, e)
	if got.Outcome != NotObserved || got.Cause != "data_fit_in_read" || step != 21 {
		t.Fatalf("got %+v step %d", got, step)
	}
}

func TestM2ComparisonBeforeToolCondition(t *testing.T) {
	ch, e := u17BFixture()
	object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read"}}}
	ch.Preimage["invocation"] = plan.Object{"tool": "read"}
	ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
	own := e.Invocations[0]
	prior := own
	prior.Key = observe.Key{"runbook": "book", "step": "before"}
	facts := *own.Run.Live
	facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
	facts.Exchanges[0].ResponseBody = []byte(`{"done":false}`)
	prior.Run.Live = &facts
	e.Captures = []observe.Invocation{prior}
	own.Run.Live.MCP = &observe.MCPFacts{Kind: "result", Cut: true}
	e.Invocations = []observe.Invocation{own}
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "remote_data_changed" {
		t.Fatalf("got %+v", got)
	}
}
