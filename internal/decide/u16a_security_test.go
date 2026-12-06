package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"testing"
)

func TestU16aSecurityRedirect(t *testing.T) {
	for _, target := range []string{"https://elsewhere.invalid/api/items", "//elsewhere.invalid/api/items"} {
		name := "Absolute"
		if target[0] == '/' {
			name = "SchemeRelative"
		}
		for _, sibling := range []bool{false, true} {
			suffix := "Assertion"
			if sibling {
				suffix = "Sibling"
			}
			t.Run(name+suffix, func(t *testing.T) {
				ch, e := authoredRequestFixture()
				literal := object(object(ch.Preimage["expected"])["literal"])
				literal["paging"] = plan.Object{"kind": "link", "part": "/next"}
				x := &e.Invocations[0].Run.Live.Exchanges[0]
				x.Status, x.Location, x.OriginalLocation = 302, "", target
				if sibling {
					object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{plan.Object{"predicate": "request_sequence", "expected": ch.Preimage["expected"]}}}}}}
					ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": "ok"}
					e.Invocations[0].Run.Stdout = []byte("ok")
					e.Invocations[0].Run.StdoutSeen = 2
				}
				got := Resolve(ch, observe.Controls{}, e)
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
					t.Fatalf("got %+v", got)
				}
			})
		}
	}
}

func TestU16aSecurityDoubleEncoded(t *testing.T) {
	for _, row := range []struct {
		name, target string
		allowed      bool
	}{
		{"Control", "/api/items%2541more", true},
		{"Dot", "/api/items%252emore", false},
		{"Slash", "/api/items%252fmore", false},
		{"Backslash", "/api/items%255cmore", false},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			x := e.Invocations[0].Run.Live.Exchanges[0]
			x.ResponseBody = strictjson.Write(plan.Object{"next": row.target})
			ch.Preimage["parameters"] = plan.Object{"enumeration": plan.Object{"paging": plan.Object{"link": "/next"}, "max_pages": strictjson.Number("3")}}
			next, done := SyncEnumerationNext(ch, 1, observe.Run{Live: &observe.LiveFacts{Exchanges: []observe.Exchange{x}}})
			if done || (next != nil) != row.allowed {
				t.Errorf("enumeration next %+v done %v", next, done)
			}
			object(object(ch.Preimage["expected"])["literal"])["paging"] = plan.Object{"kind": "link", "part": "/next"}
			e.Invocations[0].Run.Live.Exchanges[0] = x
			if row.allowed {
				y := x
				y.Position = 2
				y.Path = "items%2541more"
				y.ResponseBody = []byte(`{}`)
				e.Invocations[0].Run.Live.Exchanges = append(e.Invocations[0].Run.Live.Exchanges, y)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if row.allowed {
				if got.Outcome != "held" {
					t.Fatalf("control %+v", got)
				}
			} else if got.Outcome != NotObserved || got.Cause != "bypass" {
				t.Fatalf("pinned %+v", got)
			}
		})
	}
}

func TestU16aSecurityRedirectControls(t *testing.T) {
	for _, row := range []struct {
		name, target    string
		paged, followed bool
	}{
		{"SameOrigin", "https://upstream.invalid/api/items", true, false},
		{"Relative", "/api/items", true, false},
		{"Unpaged", "//elsewhere.invalid/api/items", false, false},
		{"NotLast", "//elsewhere.invalid/api/items", true, true},
	} {
		t.Run(row.name, func(t *testing.T) {
			ch, e := authoredRequestFixture()
			literal := object(object(ch.Preimage["expected"])["literal"])
			if row.paged {
				literal["paging"] = plan.Object{"kind": "link", "part": "/next"}
			}
			object(ch.Subject["live"])["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{plan.Object{"predicate": "request_sequence", "expected": ch.Preimage["expected"]}}}}}}
			ch.Preimage["predicate"], ch.Preimage["expected"] = "stdout_equals", plan.Object{"literal": "ok"}
			run := &e.Invocations[0].Run
			run.Stdout = []byte("ok")
			run.StdoutSeen = 2
			x := &run.Live.Exchanges[0]
			x.Status = 302
			x.OriginalLocation = row.target
			x.Location = ""
			if row.followed {
				y := *x
				y.Status = 200
				y.Ordinal = 2
				y.OriginalLocation = ""
				run.Live.Exchanges = append(run.Live.Exchanges, y)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != "held" || got.Cause != "" {
				t.Fatalf("control %+v", got)
			}
		})
	}
}
