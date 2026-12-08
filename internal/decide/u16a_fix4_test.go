package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestU16aFix4RequestTool(t *testing.T) {
	for _, name := range []string{"Input", "Cut", "Faulted", "WrongExit"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["invocation"] = plan.Object{"tool": "read"}
			object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read"}}}
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "call": plan.Object{"tool": "read"}}}}}
			e.Invocations[0].Key = observe.Key(plan.ToolCallKey(plan.ServerStartKey("book", nil, 1), "read", plan.Object{}, 1))
			m := &observe.MCPFacts{Kind: "result"}
			switch name {
			case "Input":
				m.InputRequired = true
			case "Cut":
				m.Cut = true
			case "Faulted":
				m.Faulted = true
			case "WrongExit":
				m.Kind = "error_result"
			}
			e.Invocations[0].Run.Live.MCP = m
			got, step := liveInvocationDecision(ch, e.Invocations[0].Run, e)
			if name == "WrongExit" {
				if step != 24 || got.FailureKind != "wrong_exit" {
					t.Fatalf("%+v step %d", got, step)
				}
			} else if got.Level != 0 || step != 0 {
				t.Fatalf("%+v step %d", got, step)
			}
			result := Resolve(ch, observe.Controls{}, e)
			if name == "WrongExit" {
				if result.Outcome != "not_held" || result.FailureKind != "wrong_exit" {
					t.Fatalf("resolution %+v", result)
				}
			} else if result.Outcome != "held" {
				t.Fatalf("resolution %+v", result)
			}
		})
	}
}

func TestU16aFix4CauseKey(t *testing.T) {
	for _, name := range []string{"FirstTool", "ReadStep"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			run := e.Invocations[0].Run
			run.Live.Exchanges[0].Status = 404
			pin := plan.Object{"predicate": "request_equals", "expected": plan.Object{"literal": plan.Object{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}}
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "call": plan.Object{"tool": "read"}, "checks": plan.Array{pin}}, plan.Object{"name": "sender", "call": plan.Object{"words": plan.Array{"sync"}}, "checks": plan.Array{pin}}}}}
			sent := observe.Key{"kind": "step", "runbook": "book", "step": "sender", "words": plan.Array{"sync"}}
			if name == "FirstTool" {
				sent = observe.Key(plan.ToolCallKey(plan.ServerStartKey("book", nil, 1), "read", plan.Object{}, 1))
			}
			e.Invocations = []observe.Invocation{{Key: observe.Key{"kind": "server_start", "runbook": "book"}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result"}}}}, {Key: sent, Run: run}}
			var got Result
			want := `{"key":{"arguments":{},"kind":"tool_call","position":1,"start":{"family":null,"kind":"server_start","occurrence":1,"runbook":"book"},"tool":"read"},"method":"GET","ordinal":1,"position":1}`
			if name == "ReadStep" {
				ch.Preimage["predicate"] = "stdout_equals"
				ch.Preimage["expected"] = plan.Object{"literal": "ok"}
				ch.Preimage["step"] = "reader"
				e.Invocations = []observe.Invocation{{Key: observe.Key{"kind": "step", "runbook": "book", "step": "reader"}}}
				got, _ = readExchangeDecision(ch, observe.Invocation{Key: sent, Run: run}, e)
				want = `{"key":{"kind":"step","runbook":"book","step":"sender","words":["sync"]},"method":"GET","ordinal":1,"position":1}`
			} else {
				got = liveLevel7(ch, observe.Controls{}, e)
			}
			if got.Cause != "remote_state_differs" || got.CauseExchange != want {
				t.Fatalf("%+v want exchange %s", got, want)
			}
		})
	}
}

func TestU16aFix4ListedPaging(t *testing.T) {
	for _, name := range []string{"Plain", "Cursor"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			literal := object(object(ch.Preimage["expected"])["literal"])
			literal["requests"] = plan.Array{plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}, plan.Object{"method": "GET", "path": "more", "query": plan.Array{}, "body": nil}}
			if name == "Cursor" {
				literal["paging"] = plan.Object{"kind": "cursor", "part": "/next", "param": "page"}
			}
			ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("1")}}
			e.Invocations[0].Run.End.Code = 1
			first := e.Invocations[0].Run.Live.Exchanges[0]
			first.Status = 404
			second := first
			second.Position = 2
			second.Path = "more"
			second.Status = 200
			second.ResponseBody = []byte(`{}`)
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{first, second}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != "held" {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestU16aFix4ComparedComputation(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	argv := plan.Array{"/usr/bin/printf", "value"}
	ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv}, "reads": plan.Array{}}
	ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
	prior := e.Invocations[0]
	prior.Key = observe.Key{"runbook": "book", "step": "before"}
	priorFacts := *prior.Run.Live
	priorFacts.Exchanges = append([]observe.Exchange{}, prior.Run.Live.Exchanges...)
	prior.Run.Live = &priorFacts
	prior.Run.Live.Exchanges[0].Class = "remote-failed"
	e.Captures = []observe.Invocation{prior}
	e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
	got := level6(ch, observe.Controls{}, e)
	if got.Reason != "computation_failed" {
		t.Fatalf("%+v", got)
	}
}
