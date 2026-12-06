package decide

import (
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU15GRecovery(t *testing.T) {
	for _, mode := range []plan.Mode{plan.LiveMode, plan.ReplayMode} {
		for _, name := range []string{"Handshake", "EarlierTimeout", "EarlierCrash", "DuringInvalid"} {
			t.Run(string(mode)+"_"+name, func(t *testing.T) {
				ch := plan.Check{Mode: mode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "recovers", "expected": nil, "earlier": plan.Array{}}}
				first := &observe.MCPFacts{ServerEnded: true}
				if name == "DuringInvalid" {
					first = &observe.MCPFacts{Crashed: true}
				}
				e := Evidence{Discovery: &Discovery{}}
				for _, m := range []*observe.MCPFacts{first, {ServerEnded: true}} {
					e.Invocations = append(e.Invocations, observe.Invocation{Run: observe.Run{Live: &observe.LiveFacts{Timing: observe.LiveTiming{Budget: time.Second}, MCP: m}}})
				}
				got := Resolve(ch, observe.Controls{}, e)
				if name == "DuringInvalid" {
					if got.Outcome != "not_held" || got.FailureKind != "crashed" {
						t.Fatalf("%+v", got)
					}
				} else if got.Outcome != NotObserved || got.Reason != "precondition_unmet" || got.Cause != "mcp_server_ended" {
					t.Fatalf("%+v", got)
				}
			})
		}
	}
}

func TestU15GForcedStart(t *testing.T) {
	for _, name := range []string{"FaultedHandshake", "CrashBeforeAnswer", "CouldNotStart"} {
		t.Run(name, func(t *testing.T) {
			ch, e := forcedBudgetEvidence()
			f := e.Invocations[1].Run.Live
			switch name {
			case "FaultedHandshake":
				f.MCP = &observe.MCPFacts{ServerEnded: true, Start: &observe.MCPFacts{Faulted: true}}
			case "CrashBeforeAnswer":
				f.MCP = &observe.MCPFacts{Crashed: true}
			case "CouldNotStart":
				f.CouldNotStart = true
				f.MCP = &observe.MCPFacts{}
			}
			got := Resolve(ch, observe.Controls{}, e)
			if name == "CrashBeforeAnswer" {
				if got.Outcome != "not_held" || got.FailureKind != "crashed" {
					t.Fatalf("%+v", got)
				}
				return
			}
			reason, cause := Reason("precondition_unmet"), "mcp_server_ended"
			if name == "CouldNotStart" {
				reason = "could_not_start"
				cause = ""
			}
			if got.Outcome != NotObserved || got.Reason != reason || got.Cause != cause {
				t.Fatalf("%+v", got)
			}
		})
	}
}

func TestU15GContentReaders(t *testing.T) {
	for _, name := range []string{"ItemsDepth", "SignalDepth", "NumberBounds"} {
		t.Run(name, func(t *testing.T) {
			ch, e := forcedBudgetEvidence()
			prefix, suffix := "", ""
			pointer := ""
			if name != "NumberBounds" {
				prefix = strings.Repeat(`{"n":`, 100)
				suffix = strings.Repeat(`}`, 100)
				pointer = strings.Repeat("/n", 100)
			}
			for i := range e.Invocations {
				content := string(e.Invocations[i].Run.Live.MCP.Content)
				if name == "NumberBounds" {
					content = strings.Replace(content, `"truncated":`, `"value":1e10000000,"truncated":`, 1)
				}
				e.Invocations[i].Run.Live.MCP.Content = []byte(prefix + content + suffix)
			}
			output := object(object(ch.Preimage["parameters"])["output_budget"])
			if name == "ItemsDepth" {
				output["items"] = pointer + "/records"
				output["signal"] = plan.Object{"contains": `"truncated":true`}
			}
			if name == "SignalDepth" {
				output["unit"] = "bytes"
				object(ch.Preimage["parameters"])["budget"] = strictjson.Number("2")
				output["signal"] = plan.Object{"pointer": pointer + "/truncated", "value": true}
			}
			got := Resolve(ch, observe.Controls{}, e)
			if got.Outcome != "held" {
				t.Fatalf("%+v", got)
			}
		})
	}
}
