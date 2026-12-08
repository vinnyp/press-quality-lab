package decide

import (
	"crypto/sha256"
	"fmt"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
	"strings"
	"testing"
	"time"
)

func forcedBudgetEvidence() (plan.Check, Evidence) {
	ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "forced_budget", "earlier": plan.Array{}, "expected": nil, "parameters": plan.Object{"budget": strictjson.Number("2"), "output_budget": plan.Object{"unit": "items", "items": "/records", "signal": plan.Object{"pointer": "/truncated", "value": true}}}}}
	e := Evidence{Discovery: &Discovery{}}
	for i := 0; i < 3; i++ {
		content := `{"records":[1,2,3],"truncated":false}`
		if i == 1 {
			content = `{"records":[1],"truncated":true}`
		}
		xs := []observe.Exchange{{Position: 1, Ordinal: 1, Method: "GET", Path: "items", Class: "answered", Status: 200, ResponseBody: []byte(`{"records":[1,2]}`)}}
		if i != 1 {
			xs = append(xs, observe.Exchange{Position: 2, Ordinal: 1, Method: "GET", Path: "items", Query: [][2]string{{"page", "2"}}, Class: "answered", Status: 200, ResponseBody: []byte(`{"records":[3]}`)})
		}
		e.Invocations = append(e.Invocations, observe.Invocation{Key: observe.Key{"kind": "tool_call", "tool": "read", "position": strictjson.Number("1")}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result", Content: []byte(content)}, Exchanges: xs}}})
	}
	return ch, e
}

func TestForcedBudgetConditions(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, row := range []struct {
			name, cause string
			change      func(*plan.Check, *Evidence)
		}{
			{"Prefix", "", func(*plan.Check, *Evidence) {}},
			{"Fits", "budget_fits", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.MCP.Content = []byte(`{"records":[1,2]}`) }},
			{"NonArray", "budget_fits", func(_ *plan.Check, e *Evidence) {
				e.Invocations[0].Run.Live.MCP.Content = []byte(`{"records":{"a":1}}`)
			}},
			{"MissingPointer", "budget_fits", func(_ *plan.Check, e *Evidence) { e.Invocations[0].Run.Live.MCP.Content = []byte(`{"other":[1,2,3]}`) }},
			{"ExtraRequest", "budget_diverged", func(_ *plan.Check, e *Evidence) {
				e.Invocations[1].Run.Live.Exchanges = append(e.Invocations[1].Run.Live.Exchanges, e.Invocations[0].Run.Live.Exchanges[1], observe.Exchange{Position: 3, Ordinal: 1, Method: "GET", Path: "extra", Class: "answered", Status: 200})
			}},
			{"DifferentRequest", "budget_diverged", func(_ *plan.Check, e *Evidence) { e.Invocations[1].Run.Live.Exchanges[0].Path = "other" }},
			{"UnbudgetedError", "unbudgeted_error", func(_ *plan.Check, e *Evidence) { e.Invocations[2].Run.Live.MCP.Kind = "error_result" }},
			{"UnbudgetedSignal", "unbudgeted_truncated", func(_ *plan.Check, e *Evidence) {
				e.Invocations[2].Run.Live.MCP.Content = []byte(`{"records":[1,2,3],"truncated":true}`)
			}},
			{"RemoteChanged", "remote_data_changed", func(_ *plan.Check, e *Evidence) {
				e.Invocations[2].Run.Live.Exchanges[1].ResponseBody = []byte(`{"records":[4]}`)
			}},
			{"RequestChanged", "runs_not_comparable", func(_ *plan.Check, e *Evidence) { e.Invocations[2].Run.Live.Exchanges[1].Path = "other" }},
		} {
			t.Run(string(mode)+"_"+row.name, func(t *testing.T) {
				ch, e := forcedBudgetEvidence()
				ch.Mode = mode
				row.change(&ch, &e)
				got := Resolve(ch, observe.Controls{}, e)
				want := Outcome("held")
				reason := Reason("")
				if row.cause != "" {
					want = NotObserved
					reason = "precondition_unmet"
				}
				if got.Fault != nil || got.Outcome != want || got.Cause != row.cause || got.Reason != reason {
					t.Fatalf("%+v", got)
				}
			})
		}
	}
}

func TestForcedBudgetNamesRequest(t *testing.T) {
	ch, e := forcedBudgetEvidence()
	e.Invocations[1].Run.Live.Exchanges[0].Path = "private_path_must_not_appear"
	got := Resolve(ch, observe.Controls{}, e)
	want := `{"key":{"kind":"tool_call","position":1,"tool":"read"},"method":"GET","ordinal":1,"position":1}`
	if got.Cause != "budget_diverged" || got.CauseExchange != want {
		t.Fatalf("%+v", got)
	}
}

func TestForcedBudgetPartAbsent(t *testing.T) {
	ch, e := forcedBudgetEvidence()
	object(object(ch.Preimage["parameters"])["output_budget"])["budget_part"] = plan.Object{"query": "limit"}
	e.Invocations[1].Run.Live.Exchanges[0].Query = [][2]string{{"limit", "2"}}
	got := Resolve(ch, observe.Controls{}, e)
	if got.Fault != nil || got.Outcome != "held" {
		t.Fatalf("%+v", got)
	}
}

func TestExchangeNameLimit(t *testing.T) {
	for _, n := range []int{4096, 4097, 5200} {
		t.Run(fmt.Sprintf("Size%d", n), func(t *testing.T) {
			ch, e := forcedBudgetEvidence()
			prefix := `{"key":{"arguments":{"value":"`
			suffix := `"},"kind":"tool_call","position":1,"tool":"read"},"method":"GET","ordinal":1,"position":1}`
			value := strings.Repeat("a", n-len(prefix)-len(suffix))
			e.Invocations[1].Key["arguments"] = strictjson.Object{"value": value}
			e.Invocations[1].Run.Live.Exchanges[0].Path = "different"
			want := prefix + value + suffix
			if n > 4096 {
				sum := sha256.Sum256([]byte(`{"arguments":{"value":"` + value + `"},"kind":"tool_call","position":1,"tool":"read"}`))
				want = fmt.Sprintf(`{"key":"sha256:%x","method":"GET","ordinal":1,"position":1}`, sum)
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.CauseExchange != want {
				t.Fatalf("name size %d: got %s", n, got.CauseExchange)
			}
		})
	}
}

func TestExchangeNameLongProbe(t *testing.T) {
	value := strings.Repeat("a", 5000)
	key := observe.Key{"kind": "probe", "family": "bare", "probe": nil, "words": strictjson.Array{value}, "occurrence": strictjson.Number("1")}
	sum := sha256.Sum256([]byte(`{"family":"bare","kind":"probe","occurrence":1,"probe":null,"words":["` + value + `"]}`))
	want := fmt.Sprintf(`{"key":"sha256:%x","method":"GET","ordinal":2,"position":3}`, sum)
	if got := exchangeName(key, observe.Exchange{Method: "GET", Ordinal: 2, Position: 3}); got != want {
		t.Fatalf("got %s want %s", got, want)
	}
}
