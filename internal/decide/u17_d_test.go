package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

// QL37 covers the step's paged redirect even when this check reads stdout.
// The sibling request assertion supplies paging; an unpaged step is judged.
func TestU17DPagedRedirect(t *testing.T) {
	for _, name := range []string{"FalseRed", "FalseGreen", "UnpagedRed", "UnpagedGreen"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			pin := plan.Object{"predicate": "request_sequence", "expected": plan.Object{"literal": plan.Object{"requests": plan.Array{plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}, "paging": plan.Object{"kind": "cursor", "part": "/next", "param": "page"}}}}
			paged := name == "FalseRed" || name == "FalseGreen"
			if paged {
				object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
			}
			red := name == "FalseRed" || name == "UnpagedRed"
			if red {
				e.Invocations[0].Run.Stdout = []byte("wrong")
			}
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status, x.Location, x.OriginalLocation = 302, "", "https://elsewhere.invalid/items"
			// A step 20 crash must lose to the covered exchange at step 19.
			if paged && red {
				e.Invocations[0].Run.End.SignalName = "SIGTERM"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if paged {
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" || got.CauseExchange != `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":1}` {
					t.Fatalf("got %+v", got)
				}
			} else {
				want := Outcome("held")
				if red {
					want = "not_held"
				}
				if got.Outcome != want || got.Cause != "" {
					t.Fatalf("got %+v", got)
				}
			}
		})
	}
}

func TestU17DCopyOrder(t *testing.T) {
	for _, name := range []string{"Earlier", "Relay"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			changed := e.Invocations[0]
			changed.Run = observe.Run{CopyChanged: true}
			e.Invocations = append(e.Invocations, changed)
			e.Invocations[0].Run.Live.RelayFault = true
			want := Reason("harness_fault")
			if name == "Earlier" {
				ch.Preimage["earlier"] = plan.Array{"previous"}
				e.Earlier = map[string]Result{"previous": {Outcome: "not_held"}}
				e.Membership = map[string]bool{"previous": true}
				want = "earlier_step_failed"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Reason != want || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17DCeilingOrder(t *testing.T) {
	for _, name := range []string{"Bound", "Unmatched"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			ch.Mode = plan.ReplayMode
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true}
			f.Exchanges[0].Class = "unmatched"
			want := "remote_slow"
			if name == "Bound" {
				f.ExchangeBound = true
				want = "exchange_bound"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Cause != want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17DLAE21(t *testing.T) {
	for _, name := range []string{"Relayed", "StoreOnly"} {
		t.Run(name, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			p := object(ch.Preimage["parameters"])
			p["records"] = plan.Object{"part": "/items/*", "key": "/id"}
			p["list"] = plan.Object{"words": plan.Array{"list"}, "key": "/*"}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":1},{"id":2},{"id":3}]}`)
			e.Captures = e.Invocations
			ch.Preimage["probe"] = "list"
			run := observe.Run{Stdout: []byte(`[1,1,2,2,3,3]`), Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}
			if name == "Relayed" {
				run.Live.Exchanges = append([]observe.Exchange{}, e.Captures[0].Run.Live.Exchanges...)
			} else {
				p["store_only_args"] = plan.Array{"--local"}
			}
			e.Invocations = []observe.Invocation{{Key: observe.Key(plan.ProbeKey("sync", "list", plan.Array{"list"}, 1)), Run: run}}
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Relayed" {
				if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "store_not_read_alone" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != "not_held" || got.FailureKind != "predicate" || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17DPagedRedirectRead(t *testing.T) {
	for _, name := range []string{"Covered", "Retried", "Injected", "Unpaged"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}, "reads": plan.Array{"before"}}
			paging := any(plan.Object{"kind": "cursor", "part": "/next", "param": "page"})
			if name == "Unpaged" {
				paging = nil
			}
			pin := plan.Object{"predicate": "request_sequence", "expected": plan.Object{"literal": plan.Object{"requests": plan.Array{plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}, "paging": paging}}}
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before", "words": plan.Array{"sync"}, "checks": plan.Array{pin}}, plan.Object{"name": "own", "words": plan.Array{"sync"}, "checks": plan.Array{}}}}}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			f := *before.Run.Live
			f.Exchanges = append([]observe.Exchange{}, f.Exchanges...)
			f.Exchanges[0].Status = 302
			f.Exchanges[0].OriginalLocation = "https://elsewhere.invalid/items"
			if name == "Injected" {
				f.Exchanges[0].Class = "injected"
			}
			if name == "Retried" {
				next := f.Exchanges[0]
				next.Ordinal = 2
				next.Status = 200
				next.Location = ""
				f.Exchanges = append(f.Exchanges, next)
			}
			before.Run.Live = &f
			e.Captures = []observe.Invocation{before}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Covered" {
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" || got.CauseExchange != `{"key":{"runbook":"book","step":"before"},"method":"GET","ordinal":1,"position":1}` {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != NotObserved || got.Reason != "computation_failed" || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17DCallsExceeded(t *testing.T) {
	for _, name := range []string{"Injected", "Unmatched", "Foreign", "Refusal", "Answered", "RemoteFailed", "RemoteRefused"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": nil, "max": strictjson.Number("1")}
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true, CallsExceeded: true}
			x := observe.Exchange{Method: "GET", Position: 2, Ordinal: 1, Status: 200}
			switch name {
			case "Injected":
				x.Class = "injected"
			case "Unmatched":
				x.Class = "unmatched"
			case "Foreign":
				x.Class = "foreign"
			case "Refusal":
				x.Refusal = "QL44"
			case "Answered":
				x.Class = "answered"
			case "RemoteFailed":
				x.Class = "remote-failed"
			case "RemoteRefused":
				x.Class = "remote-refused"
			}
			f.Exchanges = append(f.Exchanges, x)
			want := "remote_slow"
			if name == "Answered" || name == "RemoteFailed" || name == "RemoteRefused" {
				want = "calls_exceeded"
			}
			// A foreign exchange itself wins at step 11, before the ceiling.
			if name == "Foreign" {
				want = "foreign_credential"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Cause != want {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
