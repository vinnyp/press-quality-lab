package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func authoredRequestFixture() (plan.Check, Evidence) {
	ch, e := syncRunFixture(plan.LiveMode)
	ch.Preimage = plan.Object{"family": nil, "probe": nil, "predicate": "request_sequence", "expected": plan.Object{"literal": object(ch.Preimage["parameters"])["requests"]}, "invocation": plan.Object{"words": plan.Array{"sync"}}, "earlier": plan.Array{}, "runbook": "book", "step": "own"}
	e.Invocations[0].Key = observe.Key{"runbook": "book", "step": "own"}
	return ch, e
}
func TestU16aRequestAssertions(t *testing.T) {
	for _, row := range []struct {
		name    string
		change  func(*plan.Check, *Evidence)
		outcome Outcome
		cause   string
	}{
		{"Held", func(*plan.Check, *Evidence) {}, "held", ""},
		{"Wrong", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.Exchanges[0].Path = "wrong" }, "not_held", ""},
		{"Covered", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.Exchanges[0].Class = "remote-failed" }, NotObserved, "remote_failed"},
		{"WrongCovered", func(_ *plan.Check, e *Evidence) {
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Class = "remote-failed"
			x.Path = "wrong"
		}, "not_held", ""},
		{"ExtraCovered", func(_ *plan.Check, e *Evidence) {
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Position = 2
			x.Class = "remote-failed"
			e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
		}, "not_held", ""},
		{"NoSuccessor", func(ch *plan.Check, e *Evidence) {
			object(object(ch.Preimage["expected"])["literal"])["paging"] = plan.Object{"kind": "cursor", "part": "/next", "param": "page"}
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 304
			x.ResponseBody = []byte(`{"next":"two"}`)
			e.Invocations[0].Run.Live.Exchanges[0] = x
			x.Position = 2
			x.Status = 200
			x.Query = [][2]string{{"page", "two"}}
			x.ResponseBody = []byte(`{}`)
			e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
		}, "not_held", ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			row.change(&ch, &e)
			got := Resolve(ch, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause {
				t.Fatalf("got %+v want %s %s", got, row.outcome, row.cause)
			}
		})
	}
}
func TestU16aAnswered4xx(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": "ok"}
	e.Invocations[0].Run.Stdout = []byte("ok")
	e.Invocations[0].Run.StdoutSeen = 2
	e.Invocations[0].Run.Live.Exchanges[0].Status = 404
	pin := plan.Object{"predicate": "request_equals", "expected": plan.Object{"literal": plan.Object{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}}
	object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "remote_state_differs" {
		t.Fatalf("got %+v", got)
	}
}
func TestU16aOutputKey(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"] = "stdout_equals"
	ch.Preimage["expected"] = plan.Object{"literal": `["other"]`}
	e.Invocations[0].Run.Stdout = []byte(`["other"]`)
	e.Invocations[0].Run.StdoutSeen = 9
	live := object(ch.Subject["live"])
	live["sync"] = plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*", "response": nil}, "seed_records": nil}
	e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":"own"}]}`)
	got := Resolve(ch, observe.Controls{}, e)
	if got.Outcome != NotObserved || got.Cause != "record_key_unexplained" {
		t.Fatalf("got %+v", got)
	}
}

func TestU16aOutputKeyTwins(t *testing.T) {
	for _, row := range []struct {
		name, output, body  string
		earlier, other, cut bool
		cause               string
	}{
		{"Own", `["own"]`, `{"items":[{"id":"own"}]}`, false, false, false, ""},
		{"Earlier", `["own"]`, `{"items":[{"id":"own"}]}`, true, false, false, ""},
		{"OtherBook", `["own"]`, `{"items":[{"id":"own"}]}`, true, true, false, "record_key_unexplained"},
		{"OtherPart", `[42]`, `{"total":42,"items":[]}`, false, false, false, "record_key_unexplained"},
		{"OtherType", `["42"]`, `{"items":[{"id":42}]}`, false, false, false, "record_key_unexplained"},
		{"Integer", `[42]`, `{"items":[{"id":42}]}`, false, false, false, ""},
		{"MalformedBody", `[42]`, `{"items":[{"id":42}]} {}`, false, false, false, "record_key_unexplained"},
		{"MalformedOutput", `[42] []`, `{"items":[]}`, false, false, false, ""},
		{"Cut", `[42]`, `{"items":[]}`, false, false, true, ""},
		{"Null", `[null]`, `{"items":[]}`, false, false, false, ""},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			live := object(ch.Subject["live"])
			live["sync"] = plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*", "response": nil}, "seed_records": nil}
			run := &e.Invocations[0].Run
			run.Stdout = []byte(row.output)
			run.StdoutSeen = int64(len(run.Stdout))
			run.StdoutCut = row.cut
			run.Live.Exchanges[0].ResponseBody = []byte(row.body)
			if row.earlier {
				before := e.Invocations[0]
				before.Key = observe.Key{"runbook": "book", "step": "before"}
				if row.other {
					before.Key["runbook"] = "other"
				}
				e.Captures = append(e.Captures, before)
				run.Live = &observe.LiveFacts{Timing: run.Live.Timing}
			}
			got := outputKeySignal(ch, *run, e)
			if got.Cause != row.cause {
				t.Fatalf("got %+v want %s", got, row.cause)
			}
		})
	}
}

func TestU16aPinnedLinkOutsideBase(t *testing.T) {
	for _, row := range []struct {
		name, target string
		bypass       bool
	}{
		{"OtherOrigin", "https://elsewhere.invalid/api/items", true},
		{"OutsideBase", "/outside/items", true},
		{"RelativeOutsideBase", "../outside/items", true},
		{"InsideBase", "/api/items%41more", false},
		{"BaseBoundary", "/api", false},
		{"EncodedSlash", "/api/items%2Fmore", true},
		{"EncodedDot", "/api/items%2Emore", true},
		{"EncodedBackslash", "/api/items%5Cmore", true},
		{"DotSegment", "/api/./items", true},
		{"UserInformation", "https://supplied" + "@" + "upstream.invalid/api/items", true},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			object(object(ch.Preimage["expected"])["literal"])["paging"] = plan.Object{"kind": "link", "part": "/next"}
			e.Invocations[0].Run.Live.Exchanges[0].ResponseBody = strictjson.Write(plan.Object{"next": row.target})
			if !row.bypass {
				next := e.Invocations[0].Run.Live.Exchanges[0]
				next.Position, next.Path, next.ResponseBody = 2, "items%41more", []byte(`{}`)
				if row.name == "BaseBoundary" {
					next.Path = ""
				}
				e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, next)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if row.bypass {
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
					t.Fatalf("got %+v", got)
				}
			} else if got.Outcome != "held" || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aAnswered4xxAssertionScope(t *testing.T) {
	for _, name := range []string{"AfterEqualsEnd", "Sequence", "Equals", "Unauthorized", "Forbidden"} {
		t.Run(name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			first := plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}
			second := plan.Object{"method": "GET", "path": "more", "query": plan.Array{}, "body": nil}
			sequence := plan.Object{"predicate": "request_sequence", "expected": plan.Object{"literal": plan.Object{"requests": plan.Array{first, second}, "paging": nil}}}
			equalLiteral := plan.Object{"position": strictjson.Number("2"), "method": "GET", "path": "more", "query": plan.Array{}, "body": nil}
			equal := plan.Object{"predicate": "request_equals", "expected": plan.Object{"literal": equalLiteral}}
			checks := plan.Array{sequence, equal}
			xs := e.Invocations[0].Run.Live.Exchanges
			next := xs[0]
			next.Position = 2
			next.Path = "more"
			xs = append(xs, next)
			xs[0].Status = 404
			selected := equal
			want, cause := NotObserved, "remote_state_differs"
			if name == "Sequence" {
				selected = sequence
			}
			if name == "AfterEqualsEnd" {
				equalLiteral["position"], equalLiteral["path"] = strictjson.Number("1"), "items"
				xs[0].Status, xs[1].Status = 200, 404
				checks = plan.Array{equal}
				want, cause = "held", ""
			}
			if name == "Unauthorized" || name == "Forbidden" {
				selected = sequence
				want, cause = "held", ""
				xs[0].Status = 401
				if name == "Forbidden" {
					xs[0].Status = 403
				}
			}
			e.Invocations[0].Run.Live.Exchanges = xs
			ch.Preimage["predicate"], ch.Preimage["expected"] = selected["predicate"], selected["expected"]
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": checks}}}}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Fault != nil || got.Outcome != want || got.Cause != cause || want == "not_held" && got.FailureKind != "predicate" {
				t.Fatalf("got %+v want %s %s", got, want, cause)
			}
		})
	}
}
