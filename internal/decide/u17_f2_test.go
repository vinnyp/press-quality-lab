package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestU17F2RedirectExemptions(t *testing.T) {
	for _, row := range []struct {
		name, family, probe string
		exempt              bool
	}{
		{"Authored", "", "", false}, {"Discovery", "discovery", "discovery", true},
		{"KeyUnset", "error_path", "key_unset", true}, {"Canary", "error_path", "canary_bad_key", true},
		{"RateLimit", "error_path", "injected_429", true}, {"ServerError", "error_path", "injected_5xx", true},
		{"ClosedPort", "error_path", "closed_port", true}, {"SourceStore", "source_label", "store", true},
		{"SyncList", "sync", "list", true}, {"SyncSearch", "sync", "search", true}, {"SyncCount", "sync", "count", true},
		{"KeyLeak", "key_leak", "", true}, {"InvalidArguments", "mcp", "invalid_args", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := u17BFixture()
			if row.family != "" {
				ch.Preimage["family"] = row.family
			}
			ch.Preimage["probe"] = row.probe
			if row.name == "InvalidArguments" {
				ch.Preimage["invocation"] = plan.Object{"tool": "read", "arguments": plan.Object{}}
				object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read", "invalid_arguments": plan.Object{}}}}
				e.Invocations[0].Run.Live.MCP = &observe.MCPFacts{Kind: "result"}
			}
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status, x.Location, x.OriginalLocation = 302, "", "https://api.invalid/login"
			object(ch.Subject["live"])["origin"] = "https://api.invalid"
			object(ch.Subject["live"])["base_path"] = "/v1"
			r, step := liveInvocationDecision(ch, e.Invocations[0].Run, e)
			if (step == 15 && r.Cause == "bypass") == row.exempt {
				t.Fatalf("step %d result %+v", step, r)
			}
			if row.name == "KeyUnset" && (step != 24 || r.FailureKind != "wrong_exit") {
				t.Fatalf("QL49: %d %+v", step, r)
			}
		})
	}
}

func TestU17F2ToolStderr(t *testing.T) {
	for _, kind := range []string{"error_result", "result", "rpc_error"} {
		t.Run(kind, func(t *testing.T) {
			ch, e := u17BFixture()
			ch.Preimage["predicate"] = "stderr_contains"
			ch.Preimage["expected"] = plan.Object{"literal": "supplied"}
			ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("1")}}
			object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{plan.Object{"name": "read", "calls": nil}}}
			ch.Preimage["invocation"] = plan.Object{"tool": "read", "arguments": plan.Object{}}
			e.Invocations[0].Key = observe.Key{"kind": "tool_call", "tool": "read", "arguments": plan.Object{}, "start": plan.Object{"runbook": "book"}, "position": strictjson.Number("1")}
			run := &e.Invocations[0].Run
			run.Live.Exchanges = nil
			run.Live.MCP = &observe.MCPFacts{Kind: kind, ErrorMessage: "supplied"}
			got := Resolve(ch, observe.Controls{}, e)
			want := Outcome("not_held")
			if kind == "error_result" || kind == "rpc_error" {
				want = "held"
			}
			if got.Outcome != want || got.Cause != "" {
				t.Fatalf("got %+v want %s", got, want)
			}
		})
	}
}

func TestU17F2ReadMaximum(t *testing.T) {
	ch, e := u17BFixture()
	ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{}}, "reads": plan.Array{"before"}}
	commands := array(object(ch.Subject["live"])["commands"])
	object(commands[0])["calls"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}
	beforeCommand := plan.Object{"words": plan.Array{"read"}, "calls": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("2")}}
	object(ch.Subject["live"])["commands"] = append(commands, beforeCommand)
	object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before", "words": plan.Array{"read"}}, plan.Object{"name": "own", "words": plan.Array{"sync"}}}}}
	before := e.Invocations[0]
	before.Key = observe.Key{"runbook": "book", "step": "before"}
	before.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true}}
	for i := 1; i <= 3; i++ {
		before.Run.Live.Exchanges = append(before.Run.Live.Exchanges, observe.Exchange{Position: i, Ordinal: 1, Method: "GET", Path: "items", Class: "answered", Status: 200})
	}
	e.Captures = []observe.Invocation{before}
	got := liveLevel7(ch, observe.Controls{}, e)
	if got.Cause != "calls_exceeded" || got.CauseExchange != `{"key":{"runbook":"book","step":"before"},"method":"GET","ordinal":1,"position":3}` {
		t.Fatalf("got %+v", got)
	}
}

func TestU17F2RemoteStateUnnamed(t *testing.T) {
	for _, name := range []string{"Unasserted", "Retried"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			inv := e.Invocations[0]
			inv.Run.Live.Exchanges[0].Status = 404
			if name == "Retried" {
				next := inv.Run.Live.Exchanges[0]
				next.Ordinal = 2
				next.Status = 200
				inv.Run.Live.Exchanges = append(inv.Run.Live.Exchanges, next)
			}
			got := invocationCause(ch, inv, Result{Outcome: NotObserved, Reason: "precondition_unmet", Cause: "remote_state_differs", Level: 7})
			if got.CauseExchange != "" {
				t.Fatalf("fallback named unselected exchange: %+v", got)
			}
		})
	}
}
