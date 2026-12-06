package decide

import (
	"testing"

	"github.com/vinnyp/press-quality-lab/internal/livemask"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU16aRequestPerGrade(t *testing.T) {
	for _, row := range []string{"Expected", "Observed", "Both"} {
		t.Run(row, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			r := object(array(object(object(ch.Preimage["expected"])["literal"])["requests"])[0])
			value := "pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"
			expected, actual := "{PER_GRADE}", "{PER_GRADE}"
			if row != "Observed" {
				expected = value
			}
			if row != "Expected" {
				actual = value
			}
			r["path"], r["query"], r["body"] = "items/"+expected, plan.Array{plan.Array{"grade", expected}}, plan.Object{"grade": expected}
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Path, x.Query, x.RequestBody = "items/"+actual, [][2]string{{"grade", actual}}, []byte(`{"grade":"`+actual+`"}`)
			// The declared per-grade input is grade-owned evidence, independent of either side.
			e.Invocations[0].Run.Live.PerGrade = []string{value}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != "held" {
				t.Fatalf("got %+v", got)
			}
			ch.Mode = plan.ReplayMode
			if replay := Resolve(ch, observe.Controls{}, e); replay.Outcome != "held" {
				t.Fatalf("replay got %+v", replay)
			}
		})
	}
}

func TestU16aUnasserted4xx(t *testing.T) {
	for _, row := range []string{"Unasserted", "LaterAssertion", "EarlierAssertion", "ExpectedFailure", "Retried"} {
		t.Run(row, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": "ok"}
			e.Invocations[0].Run.Stdout = []byte("ok")
			e.Invocations[0].Run.StdoutSeen = 2
			e.Invocations[0].Run.Live.Exchanges[0].Status = 404
			want := row == "Unasserted" || row == "LaterAssertion"
			if row == "EarlierAssertion" || row == "LaterAssertion" {
				position := "1"
				if row == "LaterAssertion" {
					position = "2"
				}
				pin := plan.Object{"predicate": "request_equals", "expected": plan.Object{"literal": plan.Object{"position": strictjson.Number(position), "method": "GET", "path": "wrong", "query": plan.Array{}, "body": nil}}}
				object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
			}
			if row == "ExpectedFailure" {
				ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("1")}}
				e.Invocations[0].Run.End.Code = 1
			}
			if row == "Retried" {
				x := e.Invocations[0].Run.Live.Exchanges[0]
				x.Status = 200
				x.Ordinal = 2
				e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, x)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Cause != "" || got.Outcome != "held" || got.Unasserted4xx != want {
				t.Fatalf("got %+v want note %v", got, want)
			}
		})
	}
}

func TestU16aPagedNoSuccessor(t *testing.T) {
	for _, kind := range []string{"link", "cursor", "counter"} {
		t.Run(kind, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			literal := object(object(ch.Preimage["expected"])["literal"])
			r := object(array(literal["requests"])[0])
			literal["requests"] = append(array(literal["requests"]), r)
			paging := plan.Object{"kind": kind, "part": "/next", "param": "page", "step": nil, "limit": nil, "limit_arg": nil}
			literal["paging"] = paging
			if kind == "link" {
				paging["param"] = nil
			}
			if kind == "counter" {
				paging["part"] = nil
				paging["step"] = strictjson.Number("1")
				r["query"] = plan.Array{plan.Array{"page", "0"}}
			}
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.Status = 304
			if kind == "counter" {
				x.Query = [][2]string{{"page", "0"}}
			}
			x.ResponseBody = []byte(`{}`)
			y := x
			y.Position = 2
			y.Status = 200
			y.ResponseBody = []byte(`{"done":true}`)
			requestDeclaration(ch)["end_marker"] = plan.Object{"pointer": "/done", "value": true}
			e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{x, y}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != "not_held" || got.FailureKind != "predicate" || got.Cause != "" {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aBodyPreparation(t *testing.T) {
	for _, row := range []struct {
		name, body string
		expected   any
		volatile   plan.Array
		want       Outcome
	}{
		{"Canary", `{"value":"supplied"}`, plan.Object{"value": "pqlmasked00000001"}, nil, "held"},
		{"LiteralNotSecret", `{"value":"supplied"}`, plan.Object{"value": "original"}, nil, "not_held"},
		{"VolatileBoth", `{"clock":2,"value":1}`, plan.Object{"clock": strictjson.Number("9"), "value": strictjson.Number("1")}, plan.Array{plan.Object{"body": "/clock"}}, "held"},
		{"VolatileArray", `[0,1,2]`, plan.Array{strictjson.Number("7"), strictjson.Number("9"), strictjson.Number("2")}, plan.Array{plan.Object{"body": "/0"}}, "not_held"},
		{"Plain", `plain`, "plain", nil, "held"},
		{"Empty", "", nil, nil, "held"},
		{"Null", "null", nil, nil, "held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			object(array(object(object(ch.Preimage["expected"])["literal"])["requests"])[0])["body"] = row.expected
			ch.Preimage["volatile"] = plan.Array{plan.Object{"invocation": ch.Preimage["invocation"], "request": row.volatile}}
			e.Invocations[0].Run.Live.RequestMasker = livemask.Replay([]livemask.Credential{{Value: "supplied"}})
			e.Invocations[0].Run.Live.Exchanges[0].RequestBody = []byte(row.body)
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != row.want {
				t.Fatalf("got %+v", got)
			}
			ch.Mode = plan.ReplayMode
			if replay := Resolve(ch, observe.Controls{}, e); replay.Outcome != row.want {
				t.Fatalf("replay got %+v", replay)
			}
		})
	}
}

func TestU16aOutputKeyCommandArguments(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": `["other"]`}
	ch.Preimage["invocation"] = plan.Object{"words": plan.Array{"sync", "--json"}}
	object(ch.Subject["live"])["sync"] = plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "key": "/*", "response": nil}, "seed_records": nil}
	run := &e.Invocations[0].Run
	run.Stdout = []byte(`["other"]`)
	run.StdoutSeen = int64(len(run.Stdout))
	run.Live.Exchanges[0].ResponseBody = []byte(`{"items":[{"id":"own"}]}`)
	got := Resolve(ch, observe.Controls{}, e)
	if got.Cause != "record_key_unexplained" || got.Outcome != NotObserved {
		t.Fatalf("got %+v", got)
	}
}

func TestU16aPagingKinds(t *testing.T) {
	for _, kind := range []string{"link", "cursor", "counter"} {
		t.Run(kind, func(t *testing.T) {
			for _, row := range []string{"Held", "Wrong", "Stopped"} {
				t.Run(row, func(t *testing.T) {
					ch, e := authoredRequestFixture()
					literal := object(object(ch.Preimage["expected"])["literal"])
					paging := plan.Object{"kind": kind, "part": "/next", "param": "page", "step": nil, "limit": nil, "limit_arg": nil}
					literal["paging"] = paging
					requestDeclaration(ch)["end_marker"] = plan.Object{"pointer": "/done", "value": true}
					first := &e.Invocations[0].Run.Live.Exchanges[0]
					first.ResponseBody = []byte(`{"next":"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
					next := *first
					next.Position = 2
					next.Query = [][2]string{{"page", "{PER_GRADE}"}}
					next.ResponseBody = []byte(`{"done":true}`)
					e.Invocations[0].Run.Live.PerGrade = []string{"pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}
					if kind == "link" {
						paging["param"] = nil
						first.ResponseBody = []byte(`{"next":"/api/items%41more?grade=pql-aaaaaaaaaaaaaaaaaaaaaaaaaaaaaaaa"}`)
						next.Path = "items%41more"
						next.Query = [][2]string{{"grade", "{PER_GRADE}"}}
					}
					if kind == "counter" {
						paging["part"] = nil
						paging["step"] = strictjson.Number("2")
						object(array(literal["requests"])[0])["query"] = plan.Array{plan.Array{"page", "0"}}
						first.Query = [][2]string{{"page", "0"}}
						next.Query = [][2]string{{"page", "2"}}
					}
					if row == "Wrong" {
						if kind == "link" {
							next.Path = "itemsAmore"
						} else {
							next.Query = [][2]string{{"page", "wrong"}}
						}
					}
					if row != "Stopped" {
						e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, next)
					}
					got := Resolve(ch, observe.Controls{}, e)
					want := Outcome("held")
					if row != "Held" {
						want = "not_held"
					}
					if got.Outcome != want || got.Cause != "" {
						t.Fatalf("got %+v", got)
					}
				})
			}
		})
	}
}

func TestU16aSync4xxNote(t *testing.T) {
	for _, row := range []string{"Unpinned", "WrongPin"} {
		t.Run(row, func(t *testing.T) {
			ch, e := syncRunFixture(plan.LiveMode)
			e.Invocations[0].Run.Live.Exchanges[0].Status = 404
			if row == "Unpinned" {
				object(ch.Preimage["parameters"])["requests"] = "not_pinned"
			} else {
				e.Invocations[0].Run.Live.Exchanges[0].Path = "wrong"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Unasserted4xx != (row == "Unpinned") {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestU16aSyncStoreOutputSignal(t *testing.T) {
	ch, e := authoredRequestFixture()
	ch.Preimage["family"], ch.Preimage["probe"] = "sync", "enumeration"
	object(ch.Subject["live"])["sync"] = plan.Object{"records": plan.Object{"part": "/items/*", "key": "/id"}, "list": plan.Object{"words": plan.Array{"sync"}, "store_only_args": plan.Array{}, "key": "/*", "response": nil}, "seed_records": nil}
	run := e.Invocations[0].Run
	run.Stdout = []byte(`["stored"]`)
	run.StdoutSeen = int64(len(run.Stdout))
	got := outputKeySignal(ch, run, e)
	if got != (Result{}) {
		t.Fatalf("store only list was judged by the signal: %+v", got)
	}
}

func TestU16aRequestExpected4xx(t *testing.T) {
	for _, row := range []string{"SuccessfulStep", "ExpectedFailure"} {
		t.Run(row, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			ch.Preimage["predicate"] = "request_equals"
			ch.Preimage["expected"] = plan.Object{"literal": plan.Object{"position": strictjson.Number("1"), "method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}
			pin := plan.Object{"predicate": ch.Preimage["predicate"], "expected": ch.Preimage["expected"]}
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
			e.Invocations[0].Run.Live.Exchanges[0].Status = 404
			if row == "ExpectedFailure" {
				ch.Preimage["parameters"] = plan.Object{"exit_codes": plan.Array{strictjson.Number("1")}}
				e.Invocations[0].Run.End.Code = 1
			}
			got := Resolve(ch, observe.Controls{}, e)
			want, cause := Outcome("held"), ""
			if row == "SuccessfulStep" {
				want = NotObserved
				cause = "remote_state_differs"
			}
			if got.Outcome != want || got.Cause != cause || got.Unasserted4xx {
				t.Fatalf("got %+v", got)
			}
		})
	}
}
