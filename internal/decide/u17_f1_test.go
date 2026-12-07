package decide

import (
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU17F1ServerMayCall(t *testing.T) {
	for _, name := range []string{"Healthy", "Covered", "Bound", "RecordingBound", "Ceiling", "Shortfall", "CouldNotStart", "Handshake", "CopyChanged", "ServerEnded"} {
		t.Run(name, func(t *testing.T) {
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{"live": plan.Object{"mcp": plan.Object{"calls_per_start": plan.Object{"min": strictjson.Number("0"), "max": strictjson.Number("3")}}}}, Preimage: plan.Object{"family": nil, "runbook": "book", "step": "tool", "predicate": "stdout_equals", "expected": plan.Object{"literal": "ok"}, "invocation": plan.Object{"tool": "read"}, "parameters": plan.Object{}}}
			run := observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result"}}}
			want := true
			switch name {
			case "Covered":
				run.Live.Exchanges = []observe.Exchange{{Class: "remote-failed", Position: 1, Ordinal: 1, Method: "GET"}}
			case "Bound":
				run.Live.ExchangeBound = true
			case "RecordingBound":
				run.Live.RecordingBound = true
			case "Ceiling":
				run.Live.Timing = observe.LiveTiming{Budget: time.Second, Extended: true, Deadline: 2 * time.Second, Ceiling: 2 * time.Second, Elapsed: 2 * time.Second, AtCeiling: true}
			case "Shortfall":
				object(object(object(ch.Subject["live"])["mcp"])["calls_per_start"])["min"] = strictjson.Number("1")
			case "CouldNotStart":
				run.Live.CouldNotStart = true
				want = false
			case "Handshake":
				run.Live.MCP.Faulted = true
				want = false
			case "CopyChanged":
				run.CopyChanged = true
				want = false
			case "ServerEnded":
				run.Live.MCP.ServerEnded = true
				want = false
			}
			e := Evidence{Invocations: []observe.Invocation{{Key: observe.Key{"kind": "server_start", "runbook": "book"}, Run: run}}}
			if got := RunbookServerMayCall(ch, observe.Controls{}, e); got != want {
				t.Fatalf("may call %v want %v", got, want)
			}
			// The start still decides the completed step, even though its call ran.
			if name == "Covered" {
				call := observe.Invocation{Key: observe.Key{"kind": "tool_call", "runbook": "book", "step": "tool", "tool": "read"}, Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: &observe.MCPFacts{Kind: "result"}}}}
				e.Invocations = append(e.Invocations, call)
				if got := liveLevel7(ch, observe.Controls{}, e); got.Cause != "remote_failed" {
					t.Fatalf("lost start: %+v", got)
				}
			}
		})
	}
}

func TestU17F1RedirectScope(t *testing.T) {
	for _, name := range []string{"Covered", "OwnAssertion", "Mismatch", "AfterEnd", "AfterLimit", "Relative", "HostCase", "DefaultPort", "OtherPort", "SameOriginOutsideBase"} {
		t.Run(name, func(t *testing.T) {
			ch, e := u17BFixture()
			live := object(ch.Subject["live"])
			live["origin"], live["base_path"] = "https://api.example", "/v1"
			literal := plan.Object{"requests": plan.Array{plan.Object{"method": "GET", "path": "items", "query": plan.Array{}, "body": nil}}, "paging": plan.Object{"kind": "cursor", "part": "/next", "param": "page"}}
			pin := plan.Object{"predicate": "request_sequence", "expected": plan.Object{"literal": literal}}
			live["runbooks"] = plan.Array{plan.Object{"name": "book", "steps": plan.Array{plan.Object{"name": "own", "checks": plan.Array{pin}}}}}
			x := &e.Invocations[0].Run.Live.Exchanges[0]
			x.Status, x.Location, x.OriginalLocation = 302, "", "https://elsewhere.invalid/items"
			want := true
			switch name {
			case "OwnAssertion":
				ch.Preimage["predicate"], ch.Preimage["expected"] = pin["predicate"], pin["expected"]
			case "Mismatch":
				x.Path = "wrong"
				want = false
			case "AfterEnd", "AfterLimit":
				previous := *x
				previous.Status, previous.OriginalLocation, previous.ResponseBody = 200, "", []byte("{}")
				if name == "AfterLimit" {
					previous.ResponseBody = []byte(`{"next":"two"}`)
					object(literal["paging"])["limit"] = strictjson.Number("1")
				}
				x.Position = 2
				e.Invocations[0].Run.Live.Exchanges = []observe.Exchange{previous, *x}
				want = false
			case "Relative":
				x.OriginalLocation = "//elsewhere.invalid/items"
			case "HostCase":
				x.OriginalLocation = "https://API.EXAMPLE/v1/items"
				want = false
			case "DefaultPort":
				x.OriginalLocation = "https://api.example:443/v1/items"
				want = false
			case "OtherPort":
				x.OriginalLocation = "https://api.example:444/v1/items"
			case "SameOriginOutsideBase":
				x.OriginalLocation = "https://API.EXAMPLE:443/outside"
			}
			got := Resolve(ch, observe.Controls{}, e)
			if (got.Cause == "bypass") != want {
				t.Fatalf("got %+v covered %v", got, want)
			}
		})
	}
}
