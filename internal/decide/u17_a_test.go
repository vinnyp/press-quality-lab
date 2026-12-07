package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU17WithinStep16(t *testing.T) {
	for _, row := range []struct {
		name string
		code int
	}{{"FalseRed", 1}, {"FalseGreen", 0}} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "exit_code"
			ch.Preimage["expected"] = plan.Object{"literal": 0}
			run := observe.Run{End: observe.End{Code: row.code}, Live: &observe.LiveFacts{CouldNotStart: true, MCP: &observe.MCPFacts{ServerEnded: true}, Timing: observe.LiveTiming{Budget: time.Second}}}
			got, step := liveInvocationDecision(ch, run, e)
			if step != 16 || got.Reason != "could_not_start" || got.Cause != "" {
				t.Fatalf("got %+v step %d", got, step)
			}
		})
	}
}

func TestU17ReplayCredentialNoCause(t *testing.T) {
	ch, _ := authoredRequestFixture()
	ch.Mode = plan.ReplayMode
	live := object(ch.Subject["live"])
	live["credentials"] = plan.Array{plan.Object{"env": plan.Object{"placeholder": "Supply name"}}}
	for _, v := range array(live["commands"]) {
		object(v)["needs_credential"] = true
	}
	got := level2(ch, observe.Controls{}, Evidence{})
	if got.Reason != "placeholder_unfilled" || got.Cause != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestU17NamedExchange(t *testing.T) {
	for _, class := range []string{"foreign", "unmatched", "remote-failed", "remote-refused"} {
		t.Run(className(class), func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "exit_code"
			ch.Preimage["expected"] = plan.Object{"literal": 0}
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{{Method: "GET", Position: 2, Ordinal: 1, Class: class}}
			got := Resolve(ch, observe.Controls{}, e)
			want := `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":2}`
			if got.CauseExchange != want {
				t.Fatalf("got %+v want %s", got, want)
			}
		})
	}
}
func className(s string) string {
	if s == "remote-failed" {
		return "RemoteFailed"
	}
	if s == "remote-refused" {
		return "RemoteRefused"
	}
	return s
}

func TestU17RelayBeforeComputation(t *testing.T) {
	for _, name := range []string{"FalseRed", "FalseGreen"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}}
			ch.Preimage["predicate"] = "stdout_equals"
			e.Invocations[0].Run.Live.RelayFault = true
			comp := observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}}
			if name == "FalseGreen" {
				comp.Run.End.Code = 0
			}
			e.Invocations = append(e.Invocations, comp)
			got := Resolve(ch, observe.Controls{}, e)
			if got.Reason != "harness_fault" || got.Cause != "relay_fault" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17FirstCoveredRead(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"before"}}
	before := e.Invocations[0]
	before.Key = observe.Key{"runbook": "book", "step": "before"}
	before.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Method: "GET", Position: 1, Ordinal: 1, Class: "remote-refused"}}}
	e.Captures = []observe.Invocation{before}
	e.Invocations[0].Run.Live.Exchanges[0].Class = "remote-failed"
	got := Resolve(ch, observe.Controls{}, e)
	want := `{"key":{"runbook":"book","step":"before"},"method":"GET","ordinal":1,"position":1}`
	if got.Cause != "remote_refused" || got.CauseExchange != want {
		t.Fatalf("got %+v", got)
	}
}

func TestU17RedirectStep15(t *testing.T) {
	for _, row := range []struct {
		name string
		code int
	}{{"FalseRed", 1}, {"FalseGreen", 0}} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			e.Invocations[0].Run.End.Code = row.code
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 302
			x.OriginalLocation = "https://upstream.invalid/outside"
			got := Resolve(ch, observe.Controls{}, e)
			if got.Cause != "bypass" || got.Reason != "network_unverifiable" || got.CauseExchange != `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":1}` {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17CeilingCallsOnly(t *testing.T) {
	for _, row := range []struct {
		name  string
		class string
		want  string
	}{{"Injected", "injected", "remote_slow"}, {"Answered", "answered", "calls_exceeded"}} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true, CallsExceeded: true}
			f.Exchanges = append(f.Exchanges, observe.Exchange{Method: "GET", Position: 2, Ordinal: 1, Class: row.class, Status: 200})
			got := Resolve(ch, observe.Controls{}, e)
			if got.Cause != row.want {
				t.Fatalf("got %+v", got)
			}
			want := ""
			if row.want == "calls_exceeded" {
				want = `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":2}`
			}
			if got.CauseExchange != want {
				t.Fatalf("exchange %s want %s", got.CauseExchange, want)
			}
		})
	}
}

func TestU17PlaceholderKinds(t *testing.T) {
	for _, row := range []struct {
		name                 string
		missing, class, live bool
		cause                string
	}{
		{"MissingLiveEntry", true, false, false, "placeholder_unfilled"},
		{"ClassOnly", false, true, false, ""},
		{"LiveOnly", false, false, true, "placeholder_unfilled"},
		{"ClassAndLive", false, true, true, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, _ := authoredRequestFixture()
			if row.missing {
				object(ch.Subject["live"])["commands"] = plan.Array{}
			}
			if row.class {
				object(array(ch.Subject["commands"])[0])["class"] = plan.Object{"placeholder": "Supply class"}
			}
			if row.live {
				object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"placeholder": "Supply calls"}
			}
			got := level2(ch, observe.Controls{}, Evidence{})
			if got.Outcome != NotObserved || got.Reason != "placeholder_unfilled" || got.Cause != row.cause {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17DeclaredCallMaximum(t *testing.T) {
	for _, name := range []string{"SyncCommand", "ServerStart"} {
		t.Run(name, func(t *testing.T) {
			ch, _ := syncRunFixture(plan.LiveMode)
			ch = CommonCheck(ch)
			if name == "SyncCommand" {
				object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"max": strictjson.Number("2")}
			}
			if name == "ServerStart" {
				ch.Preimage["family"] = "mcp"
				ch.Preimage["probe"] = "start"
				object(ch.Subject["live"])["mcp"] = plan.Object{"calls_per_start": plan.Object{"max": strictjson.Number("2")}}
			}
			if n, ok := declaredMaximum(ch); !ok || n != 2 {
				t.Fatalf("maximum %d known %t", n, ok)
			}
		})
	}
}

func TestU17ComparisonBeforeExit(t *testing.T) {
	for _, row := range []struct{ name, output string }{{"FalseRed", "different"}, {"FalseGreen", "same"}} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			ch.Preimage["family"] = "determinism"
			ch.Preimage["probe"] = nil
			ch.Preimage["invocation"] = plan.Object{"words": plan.Array{"sync"}}
			first := e.Invocations[0]
			first.Run.Stdout = []byte("same")
			second := first
			second.Key = observe.Key{"family": "determinism", "occurrence": strictjson.Number("2")}
			second.Run.Stdout = []byte(row.output)
			second.Run.End.Code = 1
			e.Invocations = []observe.Invocation{first, second}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Cause != "runs_not_comparable" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17MCPFirstInvocationCondition(t *testing.T) {
	ch, e := forcedBudgetEvidence()
	e.Invocations[0].Run.Live.MCP.Cut = true
	e.Invocations[1].Run.Live.MCP.InputRequired = true
	got := Resolve(ch, observe.Controls{}, e)
	if got.Cause != "result_cut" {
		t.Fatalf("got %+v", got)
	}
	e.Invocations[0].Run.Live.MCP.InputRequired = true
	got = Resolve(ch, observe.Controls{}, e)
	if got.Cause != "mcp_input_required" {
		t.Fatalf("got %+v", got)
	}
}

func TestU17EngineKillOutsideBudget(t *testing.T) {
	for _, row := range []struct {
		name    string
		end     observe.End
		reason  Reason
		outcome Outcome
	}{
		{"EngineKill", observe.End{EngineKilled: true, SignalName: "SIGKILL"}, "harness_fault", NotObserved},
		{"NaturalSuccess", observe.End{EngineKilled: true}, "", "held"},
		{"NaturalFailure", observe.End{EngineKilled: true, Code: 1}, "", "not_held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.End = row.end
			e.Invocations[0].Run.Stdout = []byte("ok")
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != row.outcome || got.Reason != row.reason || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17CoveredIdentityKeepsPosition(t *testing.T) {
	ch, e := authoredRequestFixture()
	first := e.Invocations[0].Run.Live.Exchanges[0]
	first.Status = 404
	second := first
	second.Position = 2
	e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{first, second}
	r := syncCovered(ch, e, second, "remote_state_differs")
	got := invocationCause(ch, e.Invocations[0], r)
	want := `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":2}`
	if got.CauseExchange != want {
		t.Fatalf("got %+v", got)
	}
}

func TestU17NoCauseDecisionWitnesses(t *testing.T) {
	rows := []struct {
		name   string
		reason Reason
		change func(*plan.Check, *Evidence)
	}{
		{"Step4Class", "placeholder_unfilled", func(ch *plan.Check, _ *Evidence) {
			object(array(ch.Subject["commands"])[0])["class"] = plan.Object{"placeholder": "Supply class"}
		}},
		{"Step5", "precondition_unmet", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["family"] = "bare"
			ch.Preimage["probe"] = "bare"
			e.Discovery = &Discovery{Ran: true, Missing: true}
		}},
		{"Step6", "earlier_step_failed", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["earlier"] = plan.Array{"previous"}
			e.Earlier = map[string]Result{"previous": {Outcome: "not_held"}}
			e.Membership = map[string]bool{"previous": true}
		}},
		{"Step7", "harness_fault", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run = observe.Run{CopyChanged: true} }},
		{"Step9Computation", "computation_failed", func(ch *plan.Check, e *Evidence) {
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
		}},
		{"Step9Capture", "harness_fault", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{"before"}}}
			inv := e.Invocations[0]
			inv.Key = observe.Key{"runbook": "book", "step": "before"}
			inv.Run.StdoutCut = true
			e.Captures = []observe.Invocation{inv}
		}},
		{"Step16", "could_not_start", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.CouldNotStart = true }},
		{"Step20", "harness_fault", func(_ *plan.Check, e *Evidence) {
			e.Invocations[0].Run.End = observe.End{EngineKilled: true, Signal: 9}
		}},
		{"Step21NoCommand", "empty_target", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["family"] = "byte_bound"
			ch.Preimage["invocation"] = nil
			ch.Keys = nil
			e.Invocations = nil
		}},
		{"Step25Cut", "harness_fault", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.StdoutCut = true }},
		{"Step25StoreEmpty", "empty_target", func(ch *plan.Check, _ *Evidence) {
			ch.Preimage["family"] = "store_unchanged"
			ch.Preimage["store"] = nil
		}},

		{"Step21DiscoveryRequests", "precondition_unmet", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["family"] = "discovery"
			ch.Preimage["invocation"] = nil
			e.Invocations[0].Run.Live.Exchanges = nil
			e.Discovery = &Discovery{Ran: true, RequestBound: true, Invocations: e.Invocations}
		}},
		{"Step21DiscoveryDepth", "precondition_unmet", func(ch *plan.Check, e *Evidence) {
			ch.Preimage["family"] = "discovery"
			ch.Preimage["invocation"] = nil
			e.Invocations[0].Run.Live.Exchanges = nil
			e.Discovery = &Discovery{Ran: true, DepthBound: true, Invocations: e.Invocations}
		}},
		{"Step25StoreControl", "harness_fault", func(ch *plan.Check, _ *Evidence) {
			ch.Preimage["family"] = "store_unchanged"
			ch.Preimage["store"] = "data"
			ch.Seed = []plan.Entry{{Path: "data", Data: []byte("seed")}}
		}},
	}
	for _, row := range rows {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			row.change(&ch, &e)
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Reason != row.reason || got.Cause != "" || got.CauseExchange != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17OverrideNoCause(t *testing.T) {
	for _, name := range []string{"LivePlaceholder", "SecretOnly"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			want := Outcome("held")
			if name == "LivePlaceholder" {
				object(ch.Subject["live"])["personal_args"] = plan.Object{"placeholder": "Supply arguments"}
				want = NotObserved
			} else {
				ch.Subject["secret"] = plan.Object{"placeholder": "Supply secret"}
			}
			before := Resolve(ch, observe.Controls{}, e)
			if before.Outcome != "held" {
				t.Fatalf("control %+v", before)
			}
			got := FinalOverride(ch, before)
			if got.Outcome != want || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
			if want == NotObserved && got.Reason != "placeholder_unfilled" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
