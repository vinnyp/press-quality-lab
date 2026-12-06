package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
	"time"
)

func TestU16aAuthoredComparisons(t *testing.T) {
	for _, row := range []struct {
		name, body string
		outcome    Outcome
		cause      string
		size       int64
	}{
		{"Equal", `{"v":1}`, "held", "", 2},
		{"SmallerSide", `{"v":1}`, "held", "", 2},
		{"CredentialQuery", `{"v":1}`, "held", "", 2},
		{"DeclarationVolatile", `{"own_clock":2,"stable":1}`, "held", "", 2},
		{"VolatileToolOutput", `{"v":1}`, NotObserved, "empty_comparison", 0},
		{"Changed", `{"v":2}`, NotObserved, "remote_data_changed", 0},
		{"NoCanonicalEquality", `{"n":9007199254740993}`, NotObserved, "remote_data_changed", 0},
		{"NoCanonicalSize", `{"v":1}`, "held", "", 16},
		{"Empty", `{"v":1}`, NotObserved, "empty_comparison", 0},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "stdout_equals"
			ch.Preimage["expected"] = plan.Object{"literal": "ok"}
			ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
			own := &e.Invocations[0]
			own.Run.Stdout = []byte("ok")
			own.Run.StdoutSeen = 2
			own.Run.Live.Exchanges[0].ResponseBody = []byte(row.body)
			prior := *own
			prior.Key = observe.Key{"runbook": "book", "step": "before"}
			facts := *own.Run.Live
			prior.Run.Live = &facts
			facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
			facts.Exchanges[0].ResponseBody = []byte(`{"v":1}`)
			e.Captures = []observe.Invocation{prior}
			if row.name == "Empty" {
				own.Run.Stdout = nil
				own.Run.StdoutSeen = 0
				prior.Run.Stdout = nil
				e.Captures[0] = prior
				ch.Preimage["expected"] = plan.Object{"literal": ""}
			}
			if row.name == "DeclarationVolatile" {
				ownVol := plan.Object{"request": plan.Array{plan.Object{"query": "ownclock"}}, "response": plan.Array{"/own_clock"}}
				beforeVol := plan.Object{"request": plan.Array{plan.Object{"query": "beforeclock"}}, "response": plan.Array{"/before_clock"}}
				ch.Preimage["volatile"] = plan.Array{plan.Object{"invocation": plan.Object{"words": plan.Array{"sync"}}, "request": ownVol["request"], "response": ownVol["response"]}}
				live := object(ch.Subject["live"])
				object(array(live["commands"])[0])["volatile"] = ownVol
				live["commands"] = append(array(live["commands"]), plan.Object{"words": plan.Array{"before"}, "volatile": beforeVol})
				live["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before", "call": plan.Object{"words": plan.Array{"before"}}}, plan.Object{"name": "own", "call": plan.Object{"words": plan.Array{"sync"}}}}}}
				own.Run.Live.Exchanges[0].Query = [][2]string{{"ownclock", "one"}}
				facts.Exchanges[0].Query = [][2]string{{"beforeclock", "two"}}
				facts.Exchanges[0].ResponseBody = []byte(`{"before_clock":3,"stable":1}`)
			}
			if row.name == "CredentialQuery" {
				object(ch.Subject["live"])["credentials"] = plan.Array{plan.Object{"location": plan.Object{"query": "auth"}}}
				own.Run.Live.Exchanges[0].Query = [][2]string{{"auth", "first"}}
				facts.Exchanges[0].Query = [][2]string{{"auth", "second"}}
			}
			if row.name == "NoCanonicalEquality" {
				facts.Exchanges[0].ResponseBody = []byte(`{"n":9007199254740992}`)
			}
			if row.name == "NoCanonicalSize" {
				own.Run.Stdout = []byte("9007199254740993")
				own.Run.StdoutSeen = 16
				e.Captures[0].Run.Stdout = []byte("9007199254740993")
				ch.Preimage["expected"] = plan.Object{"literal": "9007199254740993"}
			}
			if row.name == "SmallerSide" {
				own.Run.Stdout = []byte("longer")
				own.Run.StdoutSeen = 6
				ch.Preimage["expected"] = plan.Object{"literal": "longer"}
			}
			if row.name == "VolatileToolOutput" {
				ch.Preimage["invocation"] = plan.Object{"tool": "read"}
				ch.Preimage["volatile"] = plan.Array{plan.Object{"invocation": plan.Object{"tool": "read"}, "output": plan.Array{plan.Object{"pointer": "/clock"}}}}
				own.Run.Stdout = []byte(`{"clock":1}`)
				own.Run.StdoutSeen = int64(len(own.Run.Stdout))
				e.Captures[0].Run.Stdout = []byte(`{"clock":2}`)
				ch.Preimage["expected"] = plan.Object{"literal": `{"clock":1}`}
			}
			got := liveLevel8(ch, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause || row.cause != "remote_data_changed" && (got.TargetSize == nil || *got.TargetSize != row.size) {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aAuthoredEndPredicate(t *testing.T) {
	for _, row := range []struct {
		name     string
		statuses []int
		bodies   []string
		outcome  Outcome
		cause    string
	}{
		{"Marked", []int{200}, []string{`{"done":true}`}, "held", ""},
		{"Unmarked", []int{200}, []string{`{"done":false}`}, "not_held", ""},
		{"CommandPrefix", []int{200}, []string{`{"done":false}`}, "not_held", ""},
		{"NoPage", nil, nil, "not_held", ""},
		{"PreconditionOnly", []int{200}, []string{`{"done":false}`}, "held", ""},
		{"NoPageTruncation", nil, nil, "not_held", ""},
		{"LastSuccess", []int{200, 500}, []string{`{"done":true}`, `{}`}, "held", ""},
		{"UnpinnedLaterPage", []int{200, 200}, []string{`{"done":true}`, `{"done":false}`}, "not_held", ""},
		{"PinnedEarlyMarker", []int{200, 200}, []string{`{"done":true}`, `{"done":false}`}, "not_held", ""},
		{"PinnedAfterMarker", []int{200, 200}, []string{`{"done":true}`, `{"done":false}`}, "held", ""},
		{"PinnedCursorAbsent", []int{200, 200}, []string{`{"done":false}`, `{"done":true}`}, "not_held", ""},
		{"PinnedCursorLimit", []int{200, 200}, []string{`{"done":false,"next":"two"}`, `{"done":true}`}, "not_held", ""},
		{"PinnedFailure", []int{500, 200}, []string{`{}`, `{"done":true}`}, "not_held", ""},
		{"FitsWrongExit", []int{200}, []string{`{"done":true}`}, NotObserved, "data_fit_in_read"},
		{"UnmarkedWrongExit", []int{200}, []string{`{"done":false}`}, "not_held", ""},
		{"Fits", []int{200}, []string{`{"done":true}`}, NotObserved, "data_fit_in_read"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["dimension"] = "completeness-signaling"
			ch.Preimage["predicate"] = "stdout_equals"
			comp := plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{}}
			ch.Preimage["expected"] = plan.Object{"computation": comp, "reads": plan.Array{"own"}}
			if row.name == "PreconditionOnly" {
				comp["reads"] = plan.Array{"own"}
				ch.Preimage["expected"] = plan.Object{"literal": "ok", "precondition": plan.Object{"computation": comp}}
			}

			if row.name == "FitsWrongExit" || row.name == "Fits" || row.name == "NoPageTruncation" {
				ch.Preimage["parameters"] = plan.Object{"expects_truncation": true}
			}
			requestDeclaration(ch)["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			if row.name == "CommandPrefix" {
				ch.Preimage["invocation"] = plan.Object{"words": plan.Array{"sync", "extra"}}
			}
			if row.name == "PinnedEarlyMarker" || row.name == "PinnedAfterMarker" || row.name == "PinnedCursorAbsent" || row.name == "PinnedCursorLimit" || row.name == "PinnedFailure" {
				listed := plan.Array{plan.Object{}}
				if row.name == "PinnedEarlyMarker" {
					listed = append(listed, plan.Object{})
				}
				pin := plan.Object{"predicate": "request_sequence", "expected": plan.Object{"literal": plan.Object{"requests": listed, "paging": plan.Object{"kind": "counter"}}}}
				if row.name == "PinnedCursorAbsent" || row.name == "PinnedCursorLimit" {
					paging := object(object(object(pin["expected"])["literal"])["paging"])
					paging["kind"], paging["part"] = "cursor", "/next"
					if row.name == "PinnedCursorLimit" {
						paging["limit"] = strictjson.Number("1")
					}
				}
				object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
			}

			run := &e.Invocations[0].Run
			if row.name == "FitsWrongExit" || row.name == "UnmarkedWrongExit" {
				run.End.Code = 3
				if ch.Preimage["parameters"] == nil {
					ch.Preimage["parameters"] = plan.Object{}
				}
				object(ch.Preimage["parameters"])["exit_codes"] = plan.Array{strictjson.Number("0")}
			}
			run.Stdout = []byte("ok")
			run.StdoutSeen = 2
			run.Live.Exchanges = nil
			for i, status := range row.statuses {
				class := "answered"
				if row.name == "PinnedFailure" && status == 500 {
					class = "remote-failed"
				}
				run.Live.Exchanges = append(run.Live.Exchanges, observe.Exchange{Position: i + 1, Ordinal: 1, Class: class, Status: status, ResponseBody: []byte(row.bodies[i])})
			}
			var value any = "ok"
			if row.name == "PreconditionOnly" {
				value = true
			}
			e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"runbook": "book", "step": "own", "computation": comp["argv"]}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: value}}}})
			got := liveLevel8(ch, observe.Controls{}, e)
			if row.name == "FitsWrongExit" || row.name == "UnmarkedWrongExit" {
				got = Resolve(ch, observe.Controls{}, e)
			}
			if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause || row.name == "UnmarkedWrongExit" && got.FailureKind != "predicate" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aComputedToolExit(t *testing.T) {
	for _, n := range []string{"0", "1", "2"} {
		t.Run("Code"+n, func(t *testing.T) {
			comp := plan.Object{"argv": plan.Array{"compute"}, "captures": plan.Array{}}
			ch := plan.Check{Mode: plan.LiveMode, Preimage: plan.Object{"runbook": "book", "step": "own", "invocation": plan.Object{"tool": "read"}, "predicate": "exit_code", "expected": plan.Object{"computation": comp}}}
			e := Evidence{Invocations: []observe.Invocation{{Key: observe.Key{"runbook": "book", "step": "own", "computation": comp["argv"]}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}}, Details: observe.RunDetails{Printed: &observe.PrintedValue{Value: strictjson.Number(n)}}}}}}
			got := level6(ch, observe.Controls{}, e)
			if (got.Reason == "computation_failed") != (n == "2") {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aReadStepCoverage(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok", "reads": plan.Array{"before"}}
	prior := e.Invocations[0]
	prior.Key = observe.Key{"runbook": "book", "step": "before"}
	prior.Run.Live.Exchanges[0].Status = 404
	e.Captures = []observe.Invocation{prior}
	e.Invocations = nil
	pin := plan.Object{"predicate": "request_equals", "expected": plan.Object{"literal": plan.Object{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}}
	object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "before", "call": plan.Object{"words": plan.Array{"sync"}}, "checks": plan.Array{pin}}, plan.Object{"name": "own", "call": plan.Object{"words": plan.Array{"sync"}}, "checks": plan.Array{}}}}}
	got := liveLevel7(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "remote_state_differs" {
		t.Fatalf("got %+v", got)
	}
	t.Run("MixedAcceptedCodes", func(t *testing.T) {
		ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("0"), strictjson.Number("1")}}
		if got := liveLevel7(ch, observe.Controls{}, e); got.Level != 0 {
			t.Fatalf("mixed accepted codes covered: %+v", got)
		}
	})
}

func TestU16aComparedCoverage(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok"}
	ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
	prior := e.Invocations[0]
	prior.Key = observe.Key{"runbook": "book", "step": "before"}
	facts := *prior.Run.Live
	prior.Run.Live = &facts
	facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
	facts.Exchanges[0].Class = "remote-failed"
	facts.Exchanges[0].Status = 0
	e.Captures = []observe.Invocation{prior}
	got := liveLevel7(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "remote_failed" {
		t.Fatalf("got %+v", got)
	}
}

func TestU16aComparisonBeforeExit(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok"}
	ch.Preimage["parameters"] = plan.Object{"compares": plan.Object{"steps": plan.Array{"before", "own"}}}
	prior := e.Invocations[0]
	prior.Key = observe.Key{"runbook": "book", "step": "before"}
	facts := *prior.Run.Live
	prior.Run.Live = &facts
	facts.Exchanges = append([]observe.Exchange{}, facts.Exchanges...)
	facts.Exchanges[0].ResponseBody = []byte(`{"different":true}`)
	e.Captures = []observe.Invocation{prior}
	e.Invocations[0].Run.End.Code = 1
	got := liveLevel7(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "remote_data_changed" {
		t.Fatalf("got %+v", got)
	}
	t.Run("CutOutput", func(t *testing.T) {
		e.Captures[0].Run.StdoutCut = true
		got := liveLevel7(ch, observe.Controls{}, e)
		if got.Outcome != NotObserved || got.Cause != "remote_data_changed" {
			t.Fatalf("got %+v", got)
		}
	})
}
