package decide

import (
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
	"time"
)

func u15BudgetFixture() (plan.Check, Evidence) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "expected": nil, "earlier": plan.Array{}, "parameters": plan.Object{"budget": strictjson.Number("2"), "output_budget": plan.Object{"unit": "items", "items": "/records", "signal": plan.Object{"pointer": "/truncated", "value": true}}}}}
	e := Evidence{Discovery: &Discovery{}}
	for i := 0; i < 3; i++ {
		content := `{"records":[1,2,3],"truncated":false}`
		if i == 1 {
			content = `{"records":[1],"truncated":true}`
		}
		e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result", Content: []byte(content)}, Exchanges: []observe.Exchange{{Position: 1, Method: "GET", Path: "items", Class: "answered", Status: 200, ResponseBody: []byte(`{"records":[1,2,3]}`)}}}}})
	}
	return ch, e
}

func TestU15BudgetOrderAndSize(t *testing.T) {
	for _, row := range []struct {
		name, cause string
		change      func(*plan.Check, *Evidence)
		outcome     Outcome
	}{
		{"Control", "", func(*plan.Check, *Evidence) {}, "held"},
		{"ErrorBeforeFits", "unbudgeted_error", func(_ *plan.Check, e *Evidence) {
			e.Invocations[0].Run.Live.MCP.Kind = "error_result"
			e.Invocations[0].Run.Live.MCP.Content = []byte(`{}`)
		}, NotObserved},
		{"SignalBeforeFits", "unbudgeted_truncated", func(_ *plan.Check, e *Evidence) {
			e.Invocations[0].Run.Live.MCP.Content = []byte(`{"records":[],"truncated":true}`)
		}, NotObserved},
		{"FitsBeforeExtra", "budget_fits", func(_ *plan.Check, e *Evidence) {
			e.Invocations[0].Run.Live.MCP.Content = []byte(`{"records":[]}`)
			e.Invocations[1].Run.Live.Exchanges = append(e.Invocations[1].Run.Live.Exchanges, observe.Exchange{Position: 2, Class: "answered", Method: "GET", Path: "extra", Status: 200})
		}, NotObserved},
		{"ExtraBeforeDifferent", "budget_diverged", func(_ *plan.Check, e *Evidence) {
			e.Invocations[1].Run.Live.Exchanges = append(e.Invocations[1].Run.Live.Exchanges, observe.Exchange{Position: 2, Class: "answered", Method: "GET", Path: "extra", Status: 200})
			e.Invocations[2].Run.Live.Exchanges[0].Path = "different"
		}, NotObserved},
		{"ItemsNotSmaller", "", func(_ *plan.Check, e *Evidence) {
			e.Invocations[1].Run.Live.MCP.Content = []byte(`{"records":[1,2,3],"truncated":true}`)
		}, "not_held"},
		{"BytesSmaller", "", func(ch *plan.Check, e *Evidence) { u15ByteBudget(ch, e, false) }, "held"},
		{"BytesEqual", "", func(ch *plan.Check, e *Evidence) { u15ByteBudget(ch, e, true) }, "not_held"},
	} {
		t.Run(row.name, func(t *testing.T) {
			for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
				ch, e := u15BudgetFixture()
				ch.Mode = mode
				row.change(&ch, &e)
				got := Resolve(ch, observe.Controls{}, e)
				failure := ""
				reason := Reason("")
				if row.outcome == "not_held" {
					failure = "predicate"
				}
				if row.outcome == NotObserved {
					reason = "precondition_unmet"
				}
				if got.Fault != nil || got.Outcome != row.outcome || got.Cause != row.cause || got.FailureKind != failure || got.Reason != reason {
					t.Fatalf("%s: %+v", mode, got)
				}
			}
		})
	}
}

func TestU15CallsMinimum(t *testing.T) {
	for _, n := range []int{0, 1} {
		name := "Zero"
		if n == 1 {
			name = "One"
		}
		t.Run(name, func(t *testing.T) {
			ch, e := u15BudgetFixture()
			ch.Preimage["probe"] = "call"
			ch.Subject = plan.Object{"live": plan.Object{"mcp": plan.Object{"tools": plan.Array{plan.Object{"name": "read", "calls": plan.Object{"min": strictjson.Number("1")}}}}}}
			e.Invocations = e.Invocations[:1]
			e.Invocations[0].Key = observe.Key{"kind": "tool_call", "tool": "read"}
			e.Invocations[0].Run.Live.Exchanges = e.Invocations[0].Run.Live.Exchanges[:n]
			got := Resolve(ch, observe.Controls{}, e)
			if got.Fault != nil {
				t.Fatal(got)
			}
			if n == 0 {
				if got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "bypass" {
					t.Fatal(got)
				}
			} else if got.Outcome != "held" {
				t.Fatal(got)
			}
		})
	}
}

func TestU15UnattributedPrecedence(t *testing.T) {
	ch, e := u15BudgetFixture()
	ch.Preimage["probe"] = "call"
	e.Invocations = e.Invocations[:1]
	e.Invocations[0].Run.Live.Unattributed = true
	e.Invocations[0].Run.Live.Exchanges[0].Class = "foreign"
	got := Resolve(ch, observe.Controls{}, e)
	if got.Fault != nil || got.Outcome != NotObserved || got.Reason != "network_unverifiable" || got.Cause != "unattributed_exchange" {
		t.Fatal(got)
	}
}

func u15ByteBudget(ch *plan.Check, e *Evidence, equal bool) {
	parameters := object(ch.Preimage["parameters"])
	parameters["budget"] = strictjson.Number("1024")
	object(parameters["output_budget"])["unit"] = "bytes"
	content := `{"records":["` + strings.Repeat("a", 1024) + `"],"truncated":false}`
	small := `{"records":["` + strings.Repeat("a", 1024) + `"],"truncated":true}`
	if equal {
		small += " "
	}
	e.Invocations[0].Run.Live.MCP.Content = []byte(content)
	e.Invocations[1].Run.Live.MCP.Content = []byte(small)
	e.Invocations[2].Run.Live.MCP.Content = []byte(content)
}
