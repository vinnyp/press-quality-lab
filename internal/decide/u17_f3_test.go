package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU17F3CauseExchange(t *testing.T) {
	for _, name := range []string{"Bound", "Store", "Derived", "Retried", "Interleaved"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			inv := e.Invocations[0]
			x := inv.Run.Live.Exchanges[0]
			x.Position, x.Ordinal = 1, 1
			cause := "exchange_bound"
			switch name {
			case "Bound":
				x.Closed = "bound"
			case "Store":
				cause = "store_not_read_alone"
			case "Derived":
				cause = "derived_credential_refused"
				x.Class, x.Cause, x.Status = "remote-refused", cause, 401
			case "Retried":
				cause = "remote_failed"
				x.Class, x.Status = "remote-failed", 0
			case "Interleaved":
				cause = "calls_exceeded"
			}
			inv.Run.Live.Exchanges = []observe.Exchange{x}
			position, ordinal := "1", "1"
			if name == "Retried" || name == "Interleaved" {
				retry, other := x, x
				retry.Ordinal, retry.Class, retry.Status = 2, "answered", 200
				other.Position, other.Ordinal = 2, 1
				inv.Run.Live.Exchanges = []observe.Exchange{x, other, retry}
				if name == "Retried" {
					inv.Run.Live.Exchanges = []observe.Exchange{x, retry, other}
				}
				position = "2"
				if name == "Interleaved" {
					object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("2")}
				}
			}
			got := invocationCause(ch, inv, Result{Cause: cause})
			want := `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":` + ordinal + `,"position":` + position + `}`
			if got.CauseExchange != want {
				t.Fatalf("got %+v want %s", got, want)
			}
		})
	}
}

func TestU17F3MinimumGuards(t *testing.T) {
	for _, name := range []string{"NotEveryAnswered", "ErrorResult", "StoreOnly", "Pinned"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("3"), "max": strictjson.Number("4")}
			run := e.Invocations[0].Run
			if got := liveShortfall(ch, run); got.Cause != "bypass" {
				t.Fatalf("positive control %+v", got)
			}
			switch name {
			case "NotEveryAnswered":
				retry := run.Live.Exchanges[0]
				retry.Ordinal = 2
				run.Live.Exchanges[0].Class, run.Live.Exchanges[0].Status = "remote-failed", 0
				run.Live.Exchanges = append(run.Live.Exchanges, retry)
			case "ErrorResult":
				ch.Preimage["invocation"] = plan.Object{"tool": "read", "arguments": plan.Object{}}
				object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read", "calls": plan.Object{"min": strictjson.Number("3"), "max": strictjson.Number("4")}}}}
				run.Live.Exchanges = nil
				run.Live.MCP = &observe.MCPFacts{Kind: "result"}
				if got := liveShortfall(ch, run); got.Cause != "bypass" {
					t.Fatalf("tool control %+v", got)
				}
				run.Live.MCP.Kind = "error_result"
			case "StoreOnly":
				ch.Preimage["family"], ch.Preimage["probe"] = "sync", "list"
			case "Pinned":
				ch.Preimage["family"], ch.Preimage["probe"] = "sync", "run"
				ch.Preimage["parameters"] = plan.Object{"command": plan.Array{"sync"}}
				if got := liveShortfall(ch, run); got.Cause != "bypass" {
					t.Fatalf("sync control %+v", got)
				}
				object(ch.Preimage["parameters"])["requests"] = plan.Object{}
			}
			if got := liveShortfall(ch, run); got != (Result{}) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17F3RunbookOrder(t *testing.T) {
	ch, e := u17BFixture()
	ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"own", "before"}}}
	object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before"}, plan.Object{"name": "own"}}}}
	own := e.Invocations[0]
	own.Run.Live.Exchanges[0].Class, own.Run.Live.Exchanges[0].Status = "remote-failed", 0
	before := own
	before.Key = observe.Key{"runbook": "book", "step": "before"}
	e.Captures = []observe.Invocation{own, before}
	if a, b := liveInvocationOrder(ch, before, e), liveInvocationOrder(ch, own, e); a != 0 || b != 1 {
		t.Fatalf("order before %d own %d", a, b)
	}
	got := liveLevel7(ch, observe.Controls{}, e)
	want := `{"key":{"runbook":"book","step":"before"},"method":"GET","ordinal":1,"position":1}`
	if got.Cause != "remote_failed" || got.CauseExchange != want {
		t.Fatalf("got %+v want %s", got, want)
	}
}

func TestU17F3RedirectChains(t *testing.T) {
	for _, name := range []string{"OnOrigin", "OffOrigin"} {
		t.Run(name, func(t *testing.T) {
			ch, _ := u17BFixture()
			first := observe.Exchange{Position: 1, Ordinal: 1, Method: "GET", Path: "items", Class: "answered", Status: 302, EndKnown: true, OriginalLocation: "https://upstream.invalid/api/more", Location: "/more"}
			next := observe.Exchange{Position: 2, Ordinal: 1, Method: "GET", Path: "more", Class: "answered", Status: 200, EndKnown: true}
			position, ordinal := 1, 2
			if name == "OffOrigin" {
				first.OriginalLocation = "https://elsewhere.invalid/more"
				first.Location = ""
				position, ordinal = 2, 1
			}
			xs := []observe.Exchange{first, next}
			PositionLiveExchanges(ch, xs)
			if xs[1].Position != position || xs[1].Ordinal != ordinal {
				t.Fatalf("got %+v want position %d ordinal %d", xs, position, ordinal)
			}
		})
	}
}
