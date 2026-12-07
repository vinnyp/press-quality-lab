package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func u17BFixture() (plan.Check, Evidence) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok"}
	e.Invocations[0].Run.Stdout = []byte("ok")
	object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("3")}
	return ch, e
}

func TestU17BRetry(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		t.Run(string(mode), func(t *testing.T) {
			for _, class := range []string{"remote-failed", "remote-refused"} {
				t.Run(className(class), func(t *testing.T) {
					for _, name := range []string{"UnclearedExpectedFailure", "RetryHeld", "RetryFailed", "OtherPosition"} {
						t.Run(name, func(t *testing.T) {
							ch, e := u17BFixture()
							ch.Mode = mode
							first := e.Invocations[0].Run.Live.Exchanges[0]
							first.Class = class
							first.Status = 503
							e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{first}
							want, cause := NotObserved, "remote_failed"
							if class == "remote-refused" {
								cause = "remote_refused"
							}
							if name == "UnclearedExpectedFailure" {
								ch.Preimage["predicate"] = "exit_code"
								ch.Preimage["expected"] = plan.Object{"literal": strictjson.Number("1")}
								e.Invocations[0].Run.End.Code = 1
							} else {
								next := first
								next.Ordinal = 2
								next.Class = "answered"
								next.Status = 200
								if name == "OtherPosition" {
									next.Position = 2
									next.Ordinal = 1
								} else {
									want = "held"
									cause = ""
								}
								e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, next)
								if name == "RetryFailed" {
									e.Invocations[0].Run.Stdout = []byte("wrong")
									want = "not_held"
								}
							}
							got := Resolve(ch, observe.Controls{}, e)
							if got.Outcome != want || got.Cause != cause {
								t.Fatalf("got %+v want %s %s", got, want, cause)
							}
							if want == NotObserved && (got.Reason != "precondition_unmet" || got.CauseExchange == "") {
								t.Fatalf("missing covered exchange: %+v", got)
							}
						})
					}
				})
			}
		})
	}
}

func TestU17BUnasserted4xx(t *testing.T) {
	for _, name := range []string{"Held", "Failed"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			e.Invocations[0].Run.Live.Exchanges[0].Status = 404
			want := Outcome("held")
			if name == "Failed" {
				e.Invocations[0].Run.Stdout = []byte("wrong")
				want = "not_held"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != want || !got.Unasserted4xx || got.Cause != "" || got.CauseExchange != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17BMinimum(t *testing.T) {
	for _, name := range []string{"FalseGreen", "FalseRed", "AtMinimum", "FailedInvocation", "RequestCompleteness", "MarkerCompleteness", "MarkerHeld", "OtherCheck"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			decl := object(array(object(ch.Subject["live"])["commands"])[0])
			decl["calls"] = plan.Object{"min": strictjson.Number("2"), "max": strictjson.Number("3")}
			want, cause, failure := NotObserved, "bypass", ""
			switch name {
			case "FalseRed":
				e.Invocations[0].Run.Stdout = []byte("wrong")
			case "AtMinimum":
				x := e.Invocations[0].Run.Live.Exchanges[0]
				x.Position = 2
				e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
				want = "held"
				cause = ""
			case "FailedInvocation":
				e.Invocations[0].Run.End.Code = 1
				want = "not_held"
				cause = ""
				failure = "wrong_exit"
			case "RequestCompleteness":
				ch.Preimage["predicate"] = "request_sequence"
				ch.Preimage["expected"] = plan.Object{"literal": plan.Object{"requests": plan.Array{plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}, plan.Object{"method": "GET", "path": "more", "query": plan.Array{}, "body": nil}}, "paging": nil}}
				want = "not_held"
				cause = ""
				failure = "predicate"
			case "MarkerCompleteness", "MarkerHeld", "OtherCheck":
				decl["end_marker"] = plan.Object{"pointer": "/done", "value": true}
				ch.Preimage["dimension"] = "completeness-signaling"
				ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"own"}}
				if name == "MarkerCompleteness" {
					e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"done":false}`)
					want = "not_held"
					cause = ""
					failure = "predicate"
				}
				if name == "OtherCheck" {
					ch.Preimage["dimension"] = "response-correctness"
					e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"done":false}`)
				}
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != want || got.Cause != cause || got.FailureKind != failure {
				t.Fatalf("got %+v want %s %s %s", got, want, cause, failure)
			}
			if cause == "bypass" && (got.Reason != "network_unverifiable" || got.CauseExchange != "") {
				t.Fatalf("shortfall identity: %+v", got)
			}
		})
	}
}

func TestU17BTime(t *testing.T) {
	for _, name := range []string{"RemoteFailure", "RetriedFailure", "NoFailure", "SlowHost", "BoundBeforeCeiling", "CeilingBeforeUnmatched", "UnmatchedWithoutCeiling", "NoExtension", "NullCalls", "InjectedNotCalls", "AtMaximum", "PastMaximum"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Deadline: time.Second, Elapsed: time.Second, OverBudget: true, KnownFastWithin: true}
			want, cause, failure := Outcome("not_held"), "", "over_budget"
			step := 20
			switch name {
			case "RemoteFailure", "RetriedFailure":
				f.Exchanges[0].Class = "remote-failed"
				f.Exchanges[0].Status = 503
				want = NotObserved
				cause = "remote_slow"
				failure = ""
				step = 16
				if name == "RetriedFailure" {
					x := f.Exchanges[0]
					x.Class = "answered"
					x.Status = 200
					x.Ordinal = 2
					f.Exchanges = append(f.Exchanges, x)
				}
			case "SlowHost":
				f.Timing.KnownFastWithin = false
				want = NotObserved
				cause = "host_slow"
				failure = ""
				step = 16
			case "NoExtension":
				f.Exchanges = nil
				f.Timing.AtCeiling = true
				f.Timing.Ceiling = time.Second
			case "BoundBeforeCeiling", "CeilingBeforeUnmatched", "UnmatchedWithoutCeiling", "NullCalls", "InjectedNotCalls", "AtMaximum", "PastMaximum":
				f.Timing.AtCeiling = true
				f.Timing.Extended = true
				f.Timing.Deadline = 2 * time.Second
				f.Timing.Elapsed = 2 * time.Second
				f.Timing.Ceiling = 2 * time.Second
				want = NotObserved
				cause = "remote_slow"
				failure = ""
				step = 13
				if name == "BoundBeforeCeiling" {
					f.ExchangeBound = true
					cause = "exchange_bound"
					step = 12
				}
				if name == "CeilingBeforeUnmatched" || name == "UnmatchedWithoutCeiling" {
					f.Exchanges[0].Class = "unmatched"
					if name == "UnmatchedWithoutCeiling" {
						f.Timing.AtCeiling = false
						cause = "not_recorded"
						step = 14
					}
				}
				if name == "NullCalls" {
					object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = nil
					cause = "calls_exceeded"
				}
				if name == "InjectedNotCalls" || name == "AtMaximum" || name == "PastMaximum" {
					object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("1")}
					f.Timing.CallsExceeded = true
					if name != "AtMaximum" {
						x := f.Exchanges[0]
						x.Position = 2
						if name == "InjectedNotCalls" {
							x.Class = "injected"
						} else {
							cause = "calls_exceeded"
						}
						f.Exchanges = append(f.Exchanges, x)
					}
				}
			}
			got, at := liveInvocationDecision(ch, e.Invocations[0].Run, e)
			if got.Outcome != want || got.Cause != cause || got.FailureKind != failure || at != step {
				t.Fatalf("got %+v step %d want %s %s %s step %d", got, at, want, cause, failure, step)
			}
		})
	}
}

func TestU17BRedirect(t *testing.T) {
	for _, name := range []string{"FalseGreen", "FalseRed", "RewrittenTwin", "BodyOnly"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 302
			x.OriginalLocation = "https://upstream.invalid/outside"
			want, cause := NotObserved, "bypass"
			if name == "FalseRed" {
				e.Invocations[0].Run.Stdout = []byte("wrong")
			}
			if name == "RewrittenTwin" {
				x.OriginalLocation = "https://upstream.invalid/api/items"
				x.Location = "/segment/items"
				want = "held"
				cause = ""
			}
			if name == "BodyOnly" {
				x.OriginalLocation = ""
				x.Status = 200
				x.ResponseBody = []byte(`{"link":"https://upstream.invalid/outside"}`)
				want = "held"
				cause = ""
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != want || got.Cause != cause {
				t.Fatalf("got %+v", got)
			}
			if cause != "" && (got.Reason != "network_unverifiable" || got.CauseExchange != `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":1}`) {
				t.Fatalf("redirect identity: %+v", got)
			}
		})
	}
}

func TestU17BInvalidArguments(t *testing.T) {
	for _, name := range []string{"ValidShortfall", "InvalidJudged", "InvalidRedirect", "AuthoredInvalid", "AuthoredShortfall"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			invalid := plan.Object{"shape": "invalid"}
			valid := plan.Object{"shape": "valid"}
			tool := plan.Object{"name": "read", "calls": plan.Object{"min": strictjson.Number("1"), "max": strictjson.Number("2")}, "invalid_arguments": invalid}
			object(ch.Subject["live"])["mcp"] = plan.Object{"tools": plan.Array{tool}}
			ch.Preimage["family"], ch.Preimage["probe"] = "mcp", "invalid"
			arguments := invalid
			want, cause := Outcome("not_held"), ""
			if name == "ValidShortfall" || name == "AuthoredShortfall" {
				arguments = valid
				want = NotObserved
				cause = "bypass"
				ch.Preimage["probe"] = "call"
			}
			ch.Preimage["invocation"] = plan.Object{"tool": "read", "arguments": arguments}
			e.Invocations[0].Key = observe.Key{"kind": "tool_call", "tool": "read", "arguments": arguments}
			f := e.Invocations[0].Run.Live
			f.MCP = &observe.MCPFacts{Kind: "result", Content: []byte("ok")}
			f.Exchanges = nil
			if name == "AuthoredInvalid" || name == "AuthoredShortfall" {
				ch.Preimage["family"], ch.Preimage["probe"] = nil, nil
				want = "held"
				if name == "AuthoredShortfall" {
					want = NotObserved
				}
			}
			if name == "InvalidRedirect" {
				f.Exchanges = []observe.Exchange{{Class: "answered", Status: 302, Method: "GET", Position: 1, Ordinal: 1, OriginalLocation: "https://upstream.invalid/outside"}}
				want = NotObserved
				cause = "bypass"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != want || got.Cause != cause {
				t.Fatalf("got %+v want %s %s", got, want, cause)
			}
		})
	}
}

func TestU17BComparisonBeforeShortfall(t *testing.T) {
	for _, name := range []string{"FalseGreen", "FalseRed"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			ch.Preimage["family"] = "determinism"
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = plan.Object{"min": strictjson.Number("2"), "max": strictjson.Number("3")}
			first := e.Invocations[0]
			second := first
			second.Key = observe.Key{"family": "determinism", "occurrence": strictjson.Number("2")}
			second.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "/items", Status: 200, Class: "answered", ResponseBody: []byte(`{"done":false}`)}}}
			if name == "FalseRed" {
				second.Run.Stdout = []byte("wrong")
			}
			e.Invocations = append(e.Invocations, second)
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != NotObserved || got.Cause != "remote_data_changed" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17BNullMaximum(t *testing.T) {
	for _, name := range []string{"Command", "Tool", "ServerStart"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			object(array(object(ch.Subject["live"])["commands"])[0])["calls"] = nil
			if name != "Command" {
				object(ch.Subject["live"])["mcp"] = plan.Object{"calls_per_start": nil, "tools": plan.Array{plan.Object{"name": "read", "calls": nil}}}
				ch.Preimage["family"] = "mcp"
				ch.Preimage["probe"] = "call"
				ch.Preimage["invocation"] = plan.Object{"tool": "read"}
				if name == "ServerStart" {
					ch.Preimage["probe"] = "start"
				}
			}
			if got, known := declaredMaximum(ch); !known || got != 0 {
				t.Fatalf("maximum %d known %t", got, known)
			}
			f := e.Invocations[0].Run.Live
			f.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Elapsed: 2 * time.Second, Ceiling: 2 * time.Second, AtCeiling: true}
			result := invocationCause(ch, e.Invocations[0], liveInvocationOutcome(ch, e.Invocations[0].Run, e))
			if result.Cause != "calls_exceeded" || result.CauseExchange != `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":1}` {
				t.Fatalf("got %+v", result)
			}
		})
	}
}
