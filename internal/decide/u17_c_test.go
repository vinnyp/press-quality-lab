package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU17cCoveredExchangeOrder(t *testing.T) {
	for _, name := range []string{"FalseRed", "FalseGreen", "Ordinal", "Identity"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			if name == "FalseRed" {
				e.Invocations[0].Run.Stdout = []byte("wrong")
			}
			first := observe.Exchange{Method: "GET", Position: 1, Ordinal: 1, Class: "remote-refused"}
			second := observe.Exchange{Method: "GET", Position: 2, Ordinal: 1, Class: "remote-failed"}
			if name == "Identity" {
				second.Class = "remote-refused"
			}
			if name == "Ordinal" {
				second.Position = 1
				second.Ordinal = 2
			}
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{second, first}
			got := Resolve(ch, observe.Controls{}, e)
			want := `{"key":{"runbook":"book","step":"own"},"method":"GET","ordinal":1,"position":1}`
			if got.Outcome != NotObserved || got.Cause != "remote_refused" || got.CauseExchange != want {
				t.Fatalf("got %+v want first covered refusal %s", got, want)
			}
		})
	}
}

func TestU17cCoveredReadStepOrder(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"before"}}
	ch.Subject["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before"}, plan.Object{"name": "own"}}}}
	before := e.Invocations[0]
	before.Key = observe.Key{"runbook": "book", "step": "before"}
	before.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Method: "GET", Position: 2, Ordinal: 1, Class: "remote-refused"}}}
	e.Captures = []observe.Invocation{before}
	e.Invocations[0].Run.Live.Exchanges[0].Class = "remote-failed"
	got := Resolve(ch, observe.Controls{}, e)
	if got.Cause != "remote_refused" || got.CauseExchange != `{"key":{"runbook":"book","step":"before"},"method":"GET","ordinal":1,"position":2}` {
		t.Fatalf("got %+v", got)
	}
}

func TestU17cRelayReadBeforeComputation(t *testing.T) {
	for _, name := range []string{"Read", "Compared", "Unrelated"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			argv := plan.Array{"compute"}
			ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": argv, "captures": plan.Array{}}}
			if name == "Read" {
				object(ch.Preimage["expected"])["reads"] = plan.Array{"before"}
			}
			if name == "Compared" {
				ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
			}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			before.Run.Live = &observe.LiveFacts{RelayFault: true, Timing: observe.LiveTiming{Budget: time.Second}}
			e.Captures = []observe.Invocation{before}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": argv}, Run: observe.Run{End: observe.End{Code: 1}, Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}}})
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Unrelated" {
				if got.Reason != "computation_failed" || got.Cause != "" {
					t.Fatalf("got %+v", got)
				}
				return
			}
			if got.Reason != "harness_fault" || got.Cause != "relay_fault" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU17cSecondSignal(t *testing.T) {
	for _, row := range []struct {
		name, output, body string
		cut, failed        bool
		cause              string
	}{
		{"Own", `[42]`, `{"items":[{"id":42}]}`, false, false, ""},
		{"PageCount", `[42]`, `{"total":42,"items":[]}`, false, false, "record_key_unexplained"},
		{"StringNumber", `["42"]`, `{"items":[{"id":42}]}`, false, false, "record_key_unexplained"},
		{"Cut", `[42]`, `{"items":[]}`, true, false, ""},
		{"NonJSON", `[42]`, `{"items":[{"id":42}]} []`, false, false, "record_key_unexplained"},
		{"FailedSeed", `[42]`, `{"items":[]}`, false, true, ""},
		{"UnmaskedMemory", `["supplied_value"]`, `{"items":[{"id":"supplied_value"}]}`, false, false, ""},
		{"Seeded", `[42]`, `{"items":[]}`, false, false, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			p := plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*"}, "seed_records": nil}
			object(ch.Subject["live"])["sync"] = p
			if row.failed || row.name == "Seeded" {
				p["seed_records"] = plan.Object{"argv": plan.Array{"compute"}}
				run := observe.Run{Details: observe.RunDetails{}}
				run.Details.Printed = &observe.PrintedValue{Value: plan.Array{plan.Object{"key": strictjson.Number("42"), "field": "supplied"}}}
				if row.failed {
					run.End.Code = 1
				}
				e.Captures = []observe.Invocation{{Key: observe.Key{"computation": plan.Array{"compute"}}, Run: run}}
			}
			run := &e.Invocations[0].Run
			run.Stdout = []byte(row.output)
			run.StdoutCut = row.cut
			run.Live.Exchanges[0].ResponseBody = []byte(row.body)
			got := outputKeySignal(ch, *run, e)
			if got.Cause != row.cause {
				t.Fatalf("got %+v want %s", got, row.cause)
			}
			if row.failed {
				ch.Preimage["family"] = "sync"
				ch.Preimage["parameters"] = p
				for _, probe := range []string{"list", "search", "nonsense", "count", "completeness"} {
					ch.Preimage["probe"] = probe
					got = level6(ch, observe.Controls{}, e)
					if got.Outcome != NotObserved || got.Reason != "computation_failed" || got.Cause != "" {
						t.Fatalf("%s got %+v", probe, got)
					}
					if SyncReport(ch, e)["seed_computed"] != false {
						t.Fatal("failed seed not reported")
					}
				}
			}
		})
	}
}

func TestU17cUnmatchedAndIncidental(t *testing.T) {
	for _, name := range []string{"Unmatched", "Incidental"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Mode = plan.ReplayMode
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			if name == "Unmatched" {
				e.Invocations[0].Run.Live.Exchanges[0].Class = "unmatched"
			} else {
				other := e.Invocations[0]
				other.Key = observe.Key{"runbook": "other", "step": "incidental"}
				other.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: []observe.Exchange{{Method: "GET", Class: "remote-failed", Status: 503, Position: 1, Ordinal: 1}}}
				e.Captures = append(e.Captures, other)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Unmatched" {
				if got.Outcome != NotObserved || got.Reason != "input_missing" || got.Cause != "not_recorded" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != "held" || got.Cause != "" {
				t.Fatalf("incidental failure changed check: %+v", got)
			}
		})
	}
}

func TestU17cIdempotencyRemoteChange(t *testing.T) {
	for _, name := range []string{"Changed", "Volatile", "Equal"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["dimension"] = "idempotency"
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			before.Run.Stdout = []byte("ok")
			before.Run.Live = &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, Exchanges: append([]observe.Exchange{}, before.Run.Live.Exchanges...)}
			before.Run.Live.Exchanges[0].ResponseBody = []byte(`{"n":1,"clock":1}`)
			e.Captures = []observe.Invocation{before}
			e.Invocations[0].Run.Stdout = []byte("ok")
			body := `{"n":1,"clock":2}`
			if name == "Equal" {
				body = `{"n":1,"clock":1}`
			}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(body)
			if name == "Volatile" {
				for _, v := range array(object(ch.Subject["live"])["commands"]) {
					object(v)["volatile"] = plan.Object{"response": plan.Array{"/clock"}}
				}
			}
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Changed" {
				if got.Outcome != NotObserved || got.Cause != "remote_data_changed" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != "held" || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
