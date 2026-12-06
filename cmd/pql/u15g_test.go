package main

import (
	"strings"
	"testing"
	"time"

	"github.com/vinnyp/press-quality-lab/internal/decide"
	"github.com/vinnyp/press-quality-lab/internal/mcp"
	"github.com/vinnyp/press-quality-lab/internal/observe"
	"github.com/vinnyp/press-quality-lab/internal/plan"
	"github.com/vinnyp/press-quality-lab/internal/strictjson"
)

func TestU15GObservedContent(t *testing.T) {
	for _, name := range []string{"Noncanonical", "Deep", "NumberBounds"} {
		t.Run(name, func(t *testing.T) {
			content := `{ "value":9007199254740993, "padding":"` + strings.Repeat("a", 4096) + `" }`
			if name == "Deep" {
				content = strings.Repeat(`{"n":`, 100) + `"` + strings.Repeat("a", 200) + `"` + strings.Repeat(`}`, 100)
			}
			if name == "NumberBounds" {
				content = `{"value":1e10000000,"padding":"` + strings.Repeat("a", 200) + `"}`
			}
			run := mcpObserved(mcp.Answer{Kind: "result", Result: []byte(`{"structuredContent":` + content + `}`), Timing: mcp.Timing{Budget: time.Second}})
			if name == "Noncanonical" && string(run.Live.MCP.Content) != content {
				t.Fatalf("raw content lost: %q", run.Live.MCP.Content)
			}
			ch := plan.Check{Mode: plan.LiveMode, Subject: plan.Object{}, Preimage: plan.Object{"family": "mcp", "probe": "bounding", "parameters": plan.Object{"bound": strictjson.Number("100")}, "expected": nil, "earlier": plan.Array{}}}
			got := decide.Resolve(ch, observe.Controls{}, decide.Evidence{Discovery: &decide.Discovery{}, Invocations: []observe.Invocation{{Run: run}}})
			if got.Outcome != "not_held" || got.FailureKind != "predicate" {
				t.Fatalf("%+v content=%q", got, run.Live.MCP.Content)
			}
		})
	}
}

func TestU15GObservedLaunch(t *testing.T) {
	for _, name := range []string{"CouldNotStart", "CopyChanged"} {
		t.Run(name, func(t *testing.T) {
			a := mcp.Answer{CouldNotStart: name == "CouldNotStart", CopyChanged: name == "CopyChanged"}
			run := mcpObserved(a)
			if name == "CouldNotStart" && (run.Live == nil || !run.Live.CouldNotStart) {
				t.Fatalf("launch flag lost: %+v", run)
			}
			if name == "CopyChanged" && (!run.CopyChanged || run.Live != nil) {
				t.Fatalf("copy flag lost: %+v", run)
			}
		})
	}
}
