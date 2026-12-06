package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aSequenceGaps(t *testing.T) {
	for _, name := range []string{"CounterPastMarker", "Failure404", "CursorLimit", "EqualsPositionTwo", "AnsweredRetry"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			literal := object(object(ch.Preimage["expected"])["literal"])
			run := &e.Invocations[0].Run
			want := Outcome("held")
			switch name {
			case "CounterPastMarker":
				requestDeclaration(ch)["end_marker"] = plan.Object{"pointer": "/done", "value": true}
				literal["paging"] = plan.Object{"kind": "counter", "param": "page", "step": strictjson.Number("1")}
				object(array(literal["requests"])[0])["query"] = plan.Array{plan.Array{"page", "1"}}
				run.Live.Exchanges[0].Query = [][2]string{{"page", "1"}}
				next := run.Live.Exchanges[0]
				next.Position = 2
				next.Query = [][2]string{{"page", "2"}}
				run.Live.Exchanges = append(run.Live.Exchanges, next)
				want = "not_held"
			case "Failure404":
				ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("1")}}
				run.End.Code = 1
				run.Live.Exchanges[0].Status = 404
				want = "not_held"
			case "CursorLimit":
				literal["paging"] = plan.Object{"kind": "cursor", "param": "page", "part": "/next", "limit": strictjson.Number("1")}
				run.Live.Exchanges[0].ResponseBody = []byte(`{"next":"two"}`)
			case "EqualsPositionTwo":
				ch.Preimage["predicate"] = "request_equals"
				expected := object(array(literal["requests"])[0])
				expected["position"] = strictjson.Number("2")
				ch.Preimage["expected"] = plan.Object{"literal": expected}
				next := run.Live.Exchanges[0]
				next.Position = 2
				run.Live.Exchanges[0].Path = "/different"
				run.Live.Exchanges = append(run.Live.Exchanges, next)
			case "AnsweredRetry":
				next := run.Live.Exchanges[0]
				next.Ordinal = 2
				run.Live.Exchanges[0].Class = "remote-failed"
				run.Live.Exchanges[0].Status = 0
				run.Live.Exchanges = append(run.Live.Exchanges, next)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != want || got.Cause != "" || want == "not_held" && got.FailureKind != "predicate" {
				t.Fatalf("got %+v want %s", got, want)
			}
		})
	}
}

func TestU16aComparisonGaps(t *testing.T) {
	for _, name := range []string{"Equal", "DifferentPath", "UnpairedChain", "DifferentStatus", "UnansweredChain", "CutOutput"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
			own := &e.Invocations[0]
			own.Run.Stdout = []byte("ok")
			own.Run.StdoutSeen = 2
			prior := *own
			prior.Key = observe.Key{"runbook": "book", "step": "before"}
			facts := *prior.Run.Live
			facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
			prior.Run.Live = &facts
			cause, reason := "", Reason("")
			switch name {
			case "DifferentPath":
				facts.Exchanges[0].Path = "/different"
				cause = "runs_not_comparable"
			case "UnpairedChain":
				next := facts.Exchanges[0]
				next.Position = 2
				facts.Exchanges = append(facts.Exchanges, next)
				cause = "runs_not_comparable"
			case "DifferentStatus":
				facts.Exchanges[0].Status = 201
				cause = "remote_data_changed"
			case "UnansweredChain":
				facts.Exchanges[0].Class = "remote-failed"
				facts.Exchanges[0].Status = 0
				facts.Exchanges[0].ResponseBody = nil
				facts.Exchanges[0].Ordinal = 1
				retry := facts.Exchanges[0]
				retry.Ordinal = 2
				facts.Exchanges = append(facts.Exchanges, retry)
				cause = "runs_not_comparable"
			case "CutOutput":
				prior.Run.StdoutCut = true
				reason = "harness_fault"
			}
			e.Captures = []observe.Invocation{prior}
			got := liveAuthoredComparison(ch, e)
			if cause != "" {
				reason = "precondition_unmet"
			}
			if got.Cause != cause || got.Reason != reason || (cause != "" || reason != "") && got.Outcome != NotObserved || cause == "" && reason == "" && (got.Level != 0 || got.TargetSize == nil || *got.TargetSize != 2) {
				t.Fatalf("got %+v want %s %s", got, reason, cause)
			}
		})
	}
}

func TestU16aSeedKeyGaps(t *testing.T) {
	for _, name := range []string{"Seed", "UnseededOutput", "FailedSeed", "Unexplained", "OnlyAnswered", "SearchPart", "BeforeResponse", "ErrorPath", "Response"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			sync := plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*"}, "search": plan.Object{"words": plan.Array{"search"}, "key": "/*", "response": plan.Object{"part": "/results/*", "key": "/id"}}}
			object(ch.Subject["live"])["sync"] = sync
			run := &e.Invocations[0].Run
			run.Stdout = []byte(`["own"]`)
			run.StdoutSeen = int64(len(run.Stdout))
			run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[]}`)
			want := "record_key_unexplained"
			switch name {
			case "Seed", "UnseededOutput", "FailedSeed":
				sync["seed_records"] = plan.Object{"argv": plan.Array{"compute"}}
				seed := observe.Invocation{Key: observe.Key{"computation": plan.Array{"compute"}}, Run: observe.Run{Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: plan.Array{plan.Object{"key": "own", "field": "supplied"}}}}}}
				if name == "FailedSeed" || name == "UnseededOutput" {
					run.Stdout = []byte(`["other"]`)
					run.StdoutSeen = int64(len(run.Stdout))
				}
				if name == "FailedSeed" {
					seed.Run.End.Code = 1
				}
				e.Captures = []observe.Invocation{seed}
				if name != "UnseededOutput" {
					want = ""
				}
			case "OnlyAnswered":
				run.Live.Exchanges[0].Class = "remote-failed"
				run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":"own"}]}`)
			case "SearchPart":
				run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[],"results":[{"id":"own"}]}`)
			case "BeforeResponse":
				later := *run
				facts := *run.Live
				later.Live = &facts
				facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
				facts.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":"own"}]}`)
				run.Live.Exchanges = nil
				e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "later"}, Run: later})
			case "ErrorPath":
				ch.Preimage["family"] = "error_path"
				want = ""
			case "Response":
				run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":"own"}]}`)
				want = ""
			}
			got := outputKeySignal(ch, *run, e)
			if got.Cause != want || want == "" && got.Level != 0 || want != "" && (got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.CauseExchange == "") {
				t.Fatalf("got %+v want %s", got, want)
			}
		})
	}
}

func TestU16aReadFaultGaps(t *testing.T) {
	for _, name := range []string{"Relay", "Bypass", "PagedRedirect", "UnpagedRedirect"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			expected := ch.Preimage["expected"]
			object(object(expected)["literal"])["paging"] = plan.Object{"kind": "cursor", "part": "/next", "param": "page"}
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"before"}}
			before := e.Invocations[0]
			before.Key = observe.Key{"runbook": "book", "step": "before"}
			e.Invocations = nil
			switch name {
			case "Relay":
				before.Run.Live.RelayFault = true
			case "Bypass":
				object(ch.Subject["live"])["sync"] = plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*"}}
				before.Run.Stdout = []byte(`["unexplained"]`)
				before.Run.StdoutSeen = int64(len(before.Run.Stdout))
				signal := outputKeySignal(ch, before.Run, e)
				if signal.Cause != "record_key_unexplained" {
					t.Fatalf("missing bypass signal %+v", signal)
				}
			default:
				x := &before.Run.Live.Exchanges[0]
				x.Status = 302
				x.OriginalLocation = "https://elsewhere.invalid/x"
				x.Location = ""
				if name == "PagedRedirect" {
					object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before", "call": plan.Object{"words": plan.Array{"sync"}}, "checks": plan.Array{plan.Object{"predicate": "request_sequence", "expected": expected}}}}}}
				}
			}
			e.Captures = []observe.Invocation{before}
			got := liveLevel7(ch, observe.Controls{}, e)
			if name == "Relay" {
				if got.Outcome != NotObserved || got.Reason != "harness_fault" || got.Cause != "relay_fault" {
					t.Fatalf("got %+v", got)
				}
			} else if name == "PagedRedirect" {
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Level != 0 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aSequenceSuppresses4xxNote(t *testing.T) {
	for _, name := range []string{"Pinned", "Unpinned"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			if name == "Pinned" {
				object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{plan.Object{"predicate": "request_sequence", "expected": ch.Preimage["expected"]}}}}}}
			}
			ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Live.Exchanges[0].Status = 404
			if got := unasserted4xx(ch, e); got != (name == "Unpinned") {
				t.Fatalf("note %v", got)
			}
		})
	}
}

func TestU16aPreconditionReadsOnly(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["expected"] = plan.Object{"computation": plan.Object{"argv": plan.Array{"expected"}}, "reads": plan.Array{"own"}, "precondition": plan.Object{"computation": plan.Object{"argv": plan.Array{"precondition"}, "reads": plan.Array{"before"}}}}
	before := e.Invocations[0]
	before.Key = observe.Key{"runbook": "book", "step": "before"}
	e.Captures = []observe.Invocation{before}
	for _, name := range []string{"Expected", "Precondition"} {
		t.Run(name, func(t *testing.T) {
			argv, step := "expected", "own"
			if name == "Precondition" {
				argv, step = "precondition", "before"
			}
			got := ComputationExchanges(ch, observe.Key{"computation": plan.Array{argv}}, e)
			if len(got) != 1 || got[0].Key["step"] != step {
				t.Fatalf("reads %+v want %s", got, step)
			}
		})
	}
}

func TestU16aRedirectReach(t *testing.T) {
	for _, name := range []string{"Assertion", "Sibling", "Unpaged"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			literal := object(object(ch.Preimage["expected"])["literal"])
			literal["paging"] = plan.Object{"kind": "cursor", "part": "/next", "param": "page"}
			if name != "Unpaged" {
				object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{plan.Object{"predicate": "request_sequence", "expected": ch.Preimage["expected"]}}}}}}
			}
			run := &e.Invocations[0].Run
			run.Live.Exchanges[0].Status = 302
			run.Live.Exchanges[0].OriginalLocation = "https://elsewhere.invalid/x"
			run.Live.Exchanges[0].Location = ""
			if name != "Assertion" {
				ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": "ok"}
				run.Stdout = []byte("ok")
				run.StdoutSeen = 2
			}
			got := Resolve(ch, observe.Controls{}, e)
			if name == "Unpaged" {
				if got.Outcome != "held" || got.Cause != "" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
